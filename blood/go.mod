// Bloodhound isn't written in Go. This file keeps blood/ out of the Go module around it, so that
// `go install github.com/luiscleto/shepherdr@latest` doesn't download it.
module github.com/luiscleto/shepherdr/blood

go 1.27.0
