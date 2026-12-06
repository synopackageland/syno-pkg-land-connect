// The DSM window exposes one authenticated status route. Phone and connection
// data are read from their owners using the signed-in browser session.
package main

import (
	"encoding/json"
	"log"
	"net/http/cgi"
	"os"

	policy "SynoPkgConnectMobile/internal/api"
	"github.com/synopackageland/syno-pkg-land-sdk/api"
	"github.com/synopackageland/syno-pkg-land-sdk/dsm"
)

var packageID, version, entry string

func main() {
	permissions, err := policy.Permissions()
	if err != nil {
		log.Fatal(err)
	}
	route := api.HandleRequest("app.status", api.AppStatusHandler(packageID, version, nil))
	if len(os.Args) == 2 && os.Args[1] == "--describe" && os.Getenv("GATEWAY_INTERFACE") == "" {
		methods, err := api.DescribeRoutes(permissions, route)
		if err != nil {
			log.Fatal(err)
		}
		if err = json.NewEncoder(os.Stdout).Encode(methods); err != nil {
			log.Fatal(err)
		}
		return
	}
	dsm.SetBridgeFallbackDir("/var/packages/" + packageID + "/tmp")
	auth, err := dsm.NewEntryGate(dsm.NewAuthenticator(), entry, packageID, "/var/packages/"+packageID+"/var")
	if err != nil {
		log.Fatal(err)
	}
	server, err := api.NewServerWithPermissions(auth, permissions, route)
	if err != nil {
		log.Fatal(err)
	}
	if err = cgi.Serve(api.WithRequestDeadline(server)); err != nil {
		log.Fatal(err)
	}
}
