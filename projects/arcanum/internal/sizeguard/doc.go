// Package sizeguard holds one test: no source file of the repository is as long
// as the limit for its kind. An agent reads a file whole, so a long one costs
// that read for every change to it.
package sizeguard
