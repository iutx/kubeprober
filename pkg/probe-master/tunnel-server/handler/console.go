// Copyright (c) 2021 Terminus, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// See the License for the specific language governing permissions and
// limitations under the License.

package handler

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
	v1 "k8s.io/api/core/v1"
	utilnet "k8s.io/apimachinery/pkg/util/net"
	k8sproxy "k8s.io/apimachinery/pkg/util/proxy"
	"k8s.io/client-go/rest"
	k8sTransport "k8s.io/client-go/transport"
	"sigs.k8s.io/controller-runtime/pkg/client"

	kubeproberv1 "github.com/erda-project/kubeprober/apis/v1"
	"github.com/erda-project/kubeprober/pkg/probe-master/k8sclient"
	dialclient "github.com/erda-project/kubeprober/pkg/probe-master/tunnel-client"
	"github.com/erda-project/kubeprober/pkg/probe-master/tunnel-client/clusterdialer"
)

func ClusterConsole(rw http.ResponseWriter, req *http.Request) {
	// TODO make blow correct
	vars := mux.Vars(req)
	clusterName := vars["clusterName"]

	cluster, err := k8sclient.GetCluster(clusterName)
	if err != nil {
		errMsg := fmt.Sprintf("[cluster console] failed to list cluster with name: %s", clusterName)
		logrus.Errorf(errMsg)
		rw.Write([]byte(errMsg))
		rw.WriteHeader(http.StatusInternalServerError)
		return
	}
	if cluster == nil {
		errMsg := fmt.Sprintf("[cluster console] failed to find cluster with name: %s\n", clusterName)
		rw.Write([]byte(errMsg))
		rw.WriteHeader(http.StatusBadRequest)
		return
	}

	token := cluster.Spec.ClusterConfig.Token
	if token == "" {
		errMsg := fmt.Sprintf("[cluster console] invalid token for cluster with name: %s\n", clusterName)
		rw.Write([]byte(errMsg))
		rw.WriteHeader(http.StatusInternalServerError)
		return
	}

	t, err := base64.StdEncoding.DecodeString(cluster.Spec.ClusterConfig.Token)
	if err != nil {
		errMsg := fmt.Sprintf("[cluster console] invalid token for cluster: %s\n", clusterName)
		rw.Write([]byte(errMsg))
		rw.WriteHeader(http.StatusInternalServerError)
		return
	}
	token = string(t)

	clusterclient, err := dialclient.GenerateProbeClient(cluster)
	if err != nil {
		errMsg := fmt.Sprintf("[cluster console] invalid token for cluster with name: %s\n", clusterName)
		rw.Write([]byte(errMsg))
		rw.WriteHeader(http.StatusInternalServerError)
		return
	}
	podList := &v1.PodList{}

	err = clusterclient.List(context.Background(), podList,
		client.InNamespace(cluster.Spec.ClusterConfig.ProbeNamespaces),
		client.MatchingLabels{"app": "probe-agent"})
	if err != nil {
		errMsg := fmt.Sprintf("[cluster console] failed to find probe-agent pod for cluster with name: %s\n", clusterName)
		rw.Write([]byte(errMsg))
		rw.WriteHeader(http.StatusInternalServerError)
		return
	}

	for _, pod := range podList.Items {
		if pod.Status.Phase != v1.PodRunning {
			continue
		}

		vars := url.Values{}
		vars.Add("container", "probe-agent")
		vars.Add("stdout", "1")
		vars.Add("stdin", "1")
		vars.Add("stderr", "1")
		vars.Add("tty", "1")
		vars.Add("command", "kubectl-shell.sh")
		vars.Add("command", token)

		path := fmt.Sprintf("/api/v1/namespaces/%s/pods/%s/exec", pod.Namespace, pod.Name)

		req.URL.Path = path
		req.URL.RawQuery = vars.Encode()

		proxyHandler, err := newClusterProxyHandler(cluster)
		if err != nil {
			logrus.Errorf("failed to create proxy handler for cluster %s, %v", clusterName, err)
			rw.WriteHeader(http.StatusInternalServerError)
			return
		}

		proxyHandler.ServeHTTP(rw, req)
		return
	}

	logrus.Errorf("failed to find a ready probe-agent pod for cluster %s", clusterName)
	http.Error(rw, fmt.Sprintf("cluster %s does not have a ready probe-agent pod", clusterName), http.StatusInternalServerError)
}

type proxyResponder struct{}

func (proxyResponder) Error(w http.ResponseWriter, _ *http.Request, err error) {
	logrus.Errorf("proxy error: %v", err)
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

func newClusterProxyHandler(cluster *kubeproberv1.Cluster) (http.Handler, error) {
	restConfig, err := dialclient.GenerateProbeClientConf(cluster)
	if err != nil {
		return nil, fmt.Errorf("failed to build rest config: %w", err)
	}
	restConfig.Dial = clusterdialer.DialContext(cluster.Name)

	targetHost := restConfig.Host
	if !strings.HasSuffix(targetHost, "/") {
		targetHost = targetHost + "/"
	}
	target, err := url.Parse(targetHost)
	if err != nil {
		return nil, fmt.Errorf("failed to parse target host %s: %w", targetHost, err)
	}

	transport, err := rest.TransportFor(restConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to build transport: %w", err)
	}
	upgradeTransport, err := makeUpgradeTransport(restConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to build upgrade transport: %w", err)
	}

	proxyHandler := k8sproxy.NewUpgradeAwareHandler(target, transport, false, false, proxyResponder{})
	proxyHandler.UpgradeTransport = upgradeTransport
	proxyHandler.UseRequestLocation = true
	proxyHandler.UseLocationHost = true
	return proxyHandler, nil
}

func makeUpgradeTransport(config *rest.Config) (k8sproxy.UpgradeRequestRoundTripper, error) {
	transportConfig, err := config.TransportConfig()
	if err != nil {
		return nil, err
	}
	tlsConfig, err := k8sTransport.TLSConfigFor(transportConfig)
	if err != nil {
		return nil, err
	}

	dial := (&net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
	}).DialContext
	if transportConfig.DialHolder != nil && transportConfig.DialHolder.Dial != nil {
		dial = transportConfig.DialHolder.Dial
	}

	rt := utilnet.SetOldTransportDefaults(&http.Transport{
		TLSClientConfig: tlsConfig,
		DialContext:     dial,
		Proxy:           transportConfig.Proxy,
	})

	upgrader, err := k8sTransport.HTTPWrappersForConfig(transportConfig, k8sproxy.MirrorRequest)
	if err != nil {
		return nil, err
	}

	return k8sproxy.NewUpgradeRequestRoundTripper(rt, upgrader), nil
}
