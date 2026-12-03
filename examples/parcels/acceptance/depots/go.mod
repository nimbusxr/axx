module axx.local/depots

go 1.27.0

// axx builds this pack with itself, whatever its version: this is the oldest
// it takes. kafka.RegisterPartitioner arrives in the release after v0.8.3, so
// until that release the pack builds only in axx's repository, where axx
// builds from its source; then that release goes here.
require (
	github.com/nimbusxr/axx v0.8.3
	github.com/twmb/franz-go/pkg/sr v1.9.0
	google.golang.org/protobuf v1.36.12
)
