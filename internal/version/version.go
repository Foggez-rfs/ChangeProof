// Package version хранит единственное место определения версии ChangeProof.
//
// Значение переопределяется при сборке через:
//
//	go build -ldflags "-X changeproof/internal/version.Version=v1.2.3"
package version

// Version — текущая версия ChangeProof.
var Version = "0.1.0"
