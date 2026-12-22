module cups-printer

go 1.26.1

require (
	cups-drivers v0.0.0
	cups-template v0.0.0
	golang.org/x/sys v0.51.0
)

require (
	github.com/boombuler/barcode v1.2.0 // indirect
	github.com/srwiley/oksvg v0.0.0-20221011165216-be6e8873101c // indirect
	github.com/srwiley/rasterx v0.0.0-20220730225603-2ab79fcdd4ef // indirect
	golang.org/x/image v0.44.0 // indirect
	golang.org/x/net v0.0.0-20211118161319-6a13c67c3ce4 // indirect
	golang.org/x/text v0.40.0 // indirect
)

replace cups-drivers => ../cups-drivers

replace cups-template => ../cups-template
