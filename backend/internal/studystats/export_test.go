package studystats

// Load exposes the internal loader (reused by the weekly report) to the external tests.
var Load = (*Service).load
