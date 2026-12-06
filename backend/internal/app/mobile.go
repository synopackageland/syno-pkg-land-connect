package app

import (
	"os"
	"strconv"
	"strings"
)

type mobileAvailability struct {
	Supported bool `json:"supported"`
	Installed bool `json:"installed"`
}

// DSM 7.2 opened the web-config resource to unsigned SPKs. Package Center
// checks it before install, so API.Info cannot advertise this capability.
func mobileOnDSM(version []byte) bool {
	fields := map[string]int{}
	for _, line := range strings.Split(string(version), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok || (key != "majorversion" && key != "minorversion") {
			continue
		}
		n, err := strconv.Atoi(strings.Trim(strings.TrimSpace(value), "\""))
		if err == nil {
			fields[key] = n
		}
	}
	major := fields["majorversion"]
	return major > 7 || major == 7 && fields["minorversion"] >= 2
}

type platformFeatures struct {
	Mobile           mobileAvailability `json:"mobile"`
	ProbeLoginPortal bool               `json:"probeLoginPortal"`
}

func runtimeFeatures() platformFeatures {
	version, _ := os.ReadFile("/etc.defaults/VERSION")
	pointer, err := os.Stat("/var/packages/SynoPkgConnectMobile/target/ui/m/target.json")
	modern := mobileOnDSM(version)
	return platformFeatures{
		Mobile:           mobileAvailability{Supported: modern, Installed: modern && err == nil && pointer.Mode().IsRegular()},
		ProbeLoginPortal: !modern,
	}
}
