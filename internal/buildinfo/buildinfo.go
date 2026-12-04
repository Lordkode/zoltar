// Package buildinfo expose l'identité de l'image, injectée au build par
// -ldflags (voir Dockerfile). Tree est le hash de l'arbre Git : c'est lui qui
// tague l'image (build once / promote by tree hash, ADR-0004 de zoltar-infra).
package buildinfo

// Tree est le hash de l'arbre Git (git rev-parse HEAD^{tree}).
var Tree = "dev"

// Commit est le commit qui a déclenché le build (informatif).
var Commit = "dev"
