package diagnostics

func Start(profile string) (*diagnostics, error) { return startDiagnostics(profile) }
func (d *diagnostics) Finish(clean bool)         { d.finish(clean) }
