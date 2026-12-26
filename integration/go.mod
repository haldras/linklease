module github.com/haldras/linklease/integration

go 1.27.5

require (
	github.com/haldras/linklease v0.0.0
	github.com/stretchr/testify v1.12.1
	github.com/vishvananda/netlink v1.3.1
	github.com/vishvananda/netns v0.0.5
)

require (
	github.com/cilium/ebpf v0.22.0 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/sys v0.51.0 // indirect
)

replace github.com/haldras/linklease => ..
