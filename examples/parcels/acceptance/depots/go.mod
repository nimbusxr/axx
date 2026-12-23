module axx.local/depots

go 1.27.0

// axx builds this pack with itself, whatever its version: this is the oldest
// it takes, the first with kafka.RegisterPartitioner.
require (
	github.com/nimbusxr/axx v0.8.4
	github.com/twmb/franz-go/pkg/sr v1.10.0
	google.golang.org/protobuf v1.36.12
)

require (
	github.com/bufbuild/protocompile v0.14.1 // indirect
	github.com/dlclark/regexp2/v2 v2.14.0 // indirect
	github.com/go-viper/mapstructure/v2 v2.5.0 // indirect
	github.com/iskorotkov/avro/v2 v2.35.0 // indirect
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/modern-go/reflect2 v1.0.2 // indirect
	github.com/pavlo-v-chernykh/keystore-go/v4 v4.5.0 // indirect
	github.com/pierrec/lz4/v4 v4.1.34 // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	github.com/twmb/franz-go v1.22.4 // indirect
	github.com/twmb/franz-go/pkg/kadm v1.20.1 // indirect
	github.com/twmb/franz-go/pkg/kmsg v1.15.2 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	golang.org/x/crypto v0.59.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	google.golang.org/genproto v0.0.0-20261202194610-22e8acf14972 // indirect
	software.sslmate.com/src/go-pkcs12 v0.7.4 // indirect
)
