package server

const (
	headerContentType   = "Content-Type"
	headerCacheControl  = "Cache-Control"
	cacheControlNoStore = "no-store"
	cacheControlNoCache = "no-cache"
	mimeApplicationJSON = "application/json"
	jsonKeyAvailable    = "available"
	jsonKeyError        = "error"
	jsonKeyEvents       = "events"
	jsonKeyNodes        = "nodes"
	jsonKeyStatus       = "status"
	cmdKubectl          = "kubectl"
	cmdGol              = "gol"
	cmdHelm             = "helm"
	errCantripNotFound  = "cantrip not found"
	errInvalidReqBody   = "invalid request body"
	errKubectlNotFound  = "kubectl not found in PATH"
	k8sPhasePending     = "Pending"
	statusStarted       = "started"
	logTimeLayout       = "2006/01/02 15:04:05"
	fileIndexHTML       = "index.html"
)
