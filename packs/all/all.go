// Package all lists every pack axx publishes, by name: for tests and tools
// that need all of them at once (the step reference, the skills). An axx
// for a project is built with the packs it lists, not with this package.
package all

import (
	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/packs/a2a"
	"github.com/nimbusxr/axx/packs/amqp"
	appcore "github.com/nimbusxr/axx/packs/app/core"
	"github.com/nimbusxr/axx/packs/asyncapi"
	awscore "github.com/nimbusxr/axx/packs/aws/core"
	awsdynamodb "github.com/nimbusxr/axx/packs/aws/dynamodb"
	awseventbridge "github.com/nimbusxr/axx/packs/aws/eventbridge"
	awss3 "github.com/nimbusxr/axx/packs/aws/s3"
	awssns "github.com/nimbusxr/axx/packs/aws/sns"
	awssqs "github.com/nimbusxr/axx/packs/aws/sqs"
	azureblob "github.com/nimbusxr/axx/packs/azure/blob"
	azureservicebus "github.com/nimbusxr/axx/packs/azure/servicebus"
	"github.com/nimbusxr/axx/packs/cli"
	controlsasvs "github.com/nimbusxr/axx/packs/controls/asvs"
	controlscore "github.com/nimbusxr/axx/packs/controls/core"
	controlsnist "github.com/nimbusxr/axx/packs/controls/nist"
	controlsoscal "github.com/nimbusxr/axx/packs/controls/oscal"
	coveragecore "github.com/nimbusxr/axx/packs/coverage/core"
	coveragego "github.com/nimbusxr/axx/packs/coverage/go"
	coveragejvm "github.com/nimbusxr/axx/packs/coverage/jvm"
	coveragenode "github.com/nimbusxr/axx/packs/coverage/node"
	coveragepython "github.com/nimbusxr/axx/packs/coverage/python"
	"github.com/nimbusxr/axx/packs/demo"
	"github.com/nimbusxr/axx/packs/demostudio"
	desktopcore "github.com/nimbusxr/axx/packs/desktop/core"
	desktoplinux "github.com/nimbusxr/axx/packs/desktop/linux"
	desktopmacos "github.com/nimbusxr/axx/packs/desktop/macos"
	desktopwindows "github.com/nimbusxr/axx/packs/desktop/windows"
	"github.com/nimbusxr/axx/packs/faults"
	"github.com/nimbusxr/axx/packs/files"
	gcpbigquery "github.com/nimbusxr/axx/packs/gcp/bigquery"
	gcpcore "github.com/nimbusxr/axx/packs/gcp/core"
	gcpfirestore "github.com/nimbusxr/axx/packs/gcp/firestore"
	gcppubsub "github.com/nimbusxr/axx/packs/gcp/pubsub"
	gcpstorage "github.com/nimbusxr/axx/packs/gcp/storage"
	"github.com/nimbusxr/axx/packs/graphql"
	grpcpack "github.com/nimbusxr/axx/packs/grpc"
	"github.com/nimbusxr/axx/packs/jsonrpc"
	"github.com/nimbusxr/axx/packs/kafka"
	"github.com/nimbusxr/axx/packs/logs"
	"github.com/nimbusxr/axx/packs/mail"
	"github.com/nimbusxr/axx/packs/mcp"
	mobileandroid "github.com/nimbusxr/axx/packs/mobile/android"
	mobilecore "github.com/nimbusxr/axx/packs/mobile/core"
	mobileios "github.com/nimbusxr/axx/packs/mobile/ios"
	"github.com/nimbusxr/axx/packs/mock"
	modelsandroid "github.com/nimbusxr/axx/packs/models/android"
	modelscore "github.com/nimbusxr/axx/packs/models/core"
	modelsios "github.com/nimbusxr/axx/packs/models/ios"
	modelslinux "github.com/nimbusxr/axx/packs/models/linux"
	modelsmacos "github.com/nimbusxr/axx/packs/models/macos"
	modelsweb "github.com/nimbusxr/axx/packs/models/web"
	modelswindows "github.com/nimbusxr/axx/packs/models/windows"
	"github.com/nimbusxr/axx/packs/mongo"
	"github.com/nimbusxr/axx/packs/mqtt"
	"github.com/nimbusxr/axx/packs/nats"
	"github.com/nimbusxr/axx/packs/otel"
	"github.com/nimbusxr/axx/packs/redis"
	"github.com/nimbusxr/axx/packs/rest"
	sqlpack "github.com/nimbusxr/axx/packs/sql"
	"github.com/nimbusxr/axx/packs/sse"
	weba11y "github.com/nimbusxr/axx/packs/web/a11y"
	webcore "github.com/nimbusxr/axx/packs/web/core"
	webcoverage "github.com/nimbusxr/axx/packs/web/coverage"
	weblighthouse "github.com/nimbusxr/axx/packs/web/lighthouse"
	webnetwork "github.com/nimbusxr/axx/packs/web/network"
	webscreenshots "github.com/nimbusxr/axx/packs/web/screenshots"
	"github.com/nimbusxr/axx/packs/websocket"
)

// Packs returns every published pack, keyed by its name.
func Packs() map[string]core.Pack {
	return map[string]core.Pack{
		"rest":             rest.Pack(),
		"mock":             mock.Pack(),
		"grpc":             grpcpack.Pack(),
		"jsonrpc":          jsonrpc.Pack(),
		"graphql":          graphql.Pack(),
		"mcp":              mcp.Pack(),
		"a2a":              a2a.Pack(),
		"sql":              sqlpack.Pack(),
		"mongo":            mongo.Pack(),
		"redis":            redis.Pack(),
		"kafka":            kafka.Pack(),
		"amqp":             amqp.Pack(),
		"mqtt":             mqtt.Pack(),
		"nats":             nats.Pack(),
		"logs":             logs.Pack(),
		"files":            files.Pack(),
		"mail":             mail.Pack(),
		"faults":           faults.Pack(),
		"otel":             otel.Pack(),
		"cli":              cli.Pack(),
		"websocket":        websocket.Pack(),
		"sse":              sse.Pack(),
		"asyncapi":         asyncapi.Pack(),
		"web-core":         webcore.Pack(),
		"web-screenshots":  webscreenshots.Pack(),
		"web-a11y":         weba11y.Pack(),
		"web-network":      webnetwork.Pack(),
		"web-lighthouse":   weblighthouse.Pack(),
		"web-coverage":     webcoverage.Pack(),
		"controls-asvs":    controlsasvs.Pack(),
		"controls-core":    controlscore.Pack(),
		"demo":             demo.Pack(),
		"demo-studio":      demostudio.Pack(),
		"controls-nist":    controlsnist.Pack(),
		"controls-oscal":   controlsoscal.Pack(),
		"coverage-core":    coveragecore.Pack(),
		"coverage-go":      coveragego.Pack(),
		"coverage-jvm":     coveragejvm.Pack(),
		"coverage-python":  coveragepython.Pack(),
		"coverage-node":    coveragenode.Pack(),
		"app-core":         appcore.Pack(),
		"mobile-core":      mobilecore.Pack(),
		"mobile-android":   mobileandroid.Pack(),
		"mobile-ios":       mobileios.Pack(),
		"desktop-core":     desktopcore.Pack(),
		"desktop-macos":    desktopmacos.Pack(),
		"desktop-windows":  desktopwindows.Pack(),
		"desktop-linux":    desktoplinux.Pack(),
		"models-core":      modelscore.Pack(),
		"models-ios":       modelsios.Pack(),
		"models-macos":     modelsmacos.Pack(),
		"models-linux":     modelslinux.Pack(),
		"models-windows":   modelswindows.Pack(),
		"models-android":   modelsandroid.Pack(),
		"models-web":       modelsweb.Pack(),
		"aws-core":         awscore.Pack(),
		"aws-s3":           awss3.Pack(),
		"aws-sqs":          awssqs.Pack(),
		"aws-sns":          awssns.Pack(),
		"aws-eventbridge":  awseventbridge.Pack(),
		"aws-dynamodb":     awsdynamodb.Pack(),
		"gcp-core":         gcpcore.Pack(),
		"gcp-storage":      gcpstorage.Pack(),
		"gcp-pubsub":       gcppubsub.Pack(),
		"gcp-bigquery":     gcpbigquery.Pack(),
		"gcp-firestore":    gcpfirestore.Pack(),
		"azure-blob":       azureblob.Pack(),
		"azure-servicebus": azureservicebus.Pack(),
	}
}
