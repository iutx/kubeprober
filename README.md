123123123
English | [简体中文](./README_CN.md)

# KubeProber

### [Home](https://k.erda.cloud) | [Docs](https://docs.erda.cloud/latest/manual/eco-tools/kubeprober/guides/introduction.html) | [Roadmap](./docs/roadmap.md)

## Demo
![Screenshot](https://static.erda.cloud/images/kc-en.gif)

## What is KubeProber?
KubeProber is a diagnostic tool built for large-scale Kubernetes clusters. It runs automated probes to confirm cluster health and surface issues before your users see them.

* **Large-scale ready**: Manage many clusters, configure which probes run where, and view results across all clusters in one place.
* **Cloud native**: Implemented as a Kubernetes [operator](https://kubernetes.io/docs/concepts/extend-kubernetes/operator/) with full API compatibility.
* **Extensible**: Write and ship your own diagnostic probes.

Monitoring shows you live metrics, but it cannot prove every part of a system works. KubeProber validates functionality from the outside in so you can find breakage early. Typical checks include:

* Ensure nodes are schedulable and free of unexpected taints.
* Create and delete pods to validate the full Kubernetes–kubelet–container runtime path.
* Create a service and test connectivity to confirm kube-proxy is working.
* Resolve internal and external domains to verify CoreDNS health.
* Reach an ingress hostname to confirm the ingress stack works end to end.
* Create and delete namespaces to verify related webhooks.
* Run put/get/delete against etcd.
* Exercise MySQL through `mysql-client`.
* Simulate user login and business flows to catch broken critical paths.
* Check for expired certificates and cloud resources.
* …and more.

## Architecture
![Kubeprober Architecture](./docs/assets/architecture.jpg)

### probe-master

Runs in the management cluster. It maintains two CRDs: `Cluster` (the managed clusters) and `Probe` (built-in and custom probes). It watches both, pushes the latest probe configs to managed clusters, and exposes an API to view their diagnostic results.

### probe-agent

Runs in each managed cluster. It shares the `Probe` CRD definition with the master, executes probes, and records results in the `ProbeStatus` CRD. View results with `kubectl get probestatus` in the managed cluster.

## Getting started
Follow the [installation guide](https://docs.erda.cloud/latest/manual/eco-tools/kubeprober/guides/install.html).

## To start developing kubeprober
You can run and build probe-master and probe-agent locally. Ensure `~/.kube/config` points to a reachable Kubernetes cluster.

### Install CRDs and webhook resources
```
make dev
```

### Run probe-master
```
APP=probe-master make run
```

### Run probe-tunnel
```
# export env from the Cluster CRD you created
export PROBE_MASTER_ADDR="http://127.0.0.1:8088"
export CLUSTER_NAME="moon"
export SECRET_KEY="a944499f-97f3-4986-89fa-bc7dfc7e009a" 

# run probe-agent
APP=probe-tunnel make run
```

### Run probe-agent
```
APP=probe-agent make run
```

Probe-agent parameter precedence:
```
# Each row takes precedence over the row below it (e.g., --cluster-name)
flag       --cluster-name
env          CLUSTER_NAME
config       cluster_name
default
```

### Build binaries
```
APP=probe-master make build
APP=probe-agent make build
```

### Build images
```
# build with default version: latest
# output image format: kubeprober/probe-master:latest
APP=probe-master make docker-build

# build with custom version: v0.0.1
# output image format: kubeprober/probe-master:v0.0.1
APP=probe-master V=v0.0.1 make docker-build

# build with default version: latest
APP=probe-agent make docker-build

# push with default version: latest
APP=probe-agent make docker-push

# build & push
APP=probe-agent make docker-build-push
```

### Write your prober
[custom probes](./probers/README.md)

## Contributing
Contributions are welcome. See [Contributing to KubeProber](CONTRIBUTING.md) for details.

## Contact Us
If you have any questions, please feel free to contact us.

- Email: erda@terminus.io
- Zhihu：[Erda技术团队](https://www.zhihu.com/people/erda-project) (A Chinese knowledge community, similar to Quora.)
- WeChat Official Account:

    ![Erda WeChat](./docs/assets/wechat-small.jpg)

## License

KubeProber is under the Apache 2.0 license. See the [LICENSE](LICENSE) file for details.
