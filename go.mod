module patrickbrosi.de/gtfs2vdv452

go 1.23.3

replace patrickbrosi.de/vdv452parser => ../vdv452parser

replace patrickbrosi.de/vdv452writer => ../vdv452writer

replace patrickbrosi.de/x10parser => ../x10parser

replace patrickbrosi.de/x10writer => ../x10writer

require (
	github.com/patrickbr/gtfsparser v0.0.0-20241126214056-b91acd0d3112
	github.com/patrickbr/gtfstidy v0.0.0-20241127205707-504cb68c2d6e
	github.com/spf13/pflag v1.0.5
	patrickbrosi.de/vdv452parser v0.0.0-00010101000000-000000000000
	patrickbrosi.de/vdv452writer v0.0.0-00010101000000-000000000000
)

require (
	github.com/klauspost/compress v1.17.7 // indirect
	github.com/pebbe/go-proj-4 v5.0.0+incompatible // indirect
	github.com/valyala/fastjson v1.6.4 // indirect
	golang.org/x/exp v0.0.0-20240314144324-c7f7c6466f7f // indirect
	golang.org/x/text v0.21.0 // indirect
	patrickbrosi.de/x10parser v0.0.0-00010101000000-000000000000 // indirect
	patrickbrosi.de/x10writer v0.0.0-00010101000000-000000000000 // indirect
)
