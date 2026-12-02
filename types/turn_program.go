package types

// CyberAccessProgram identifies a cyber access program for explicit turn
// selection (RunOptions.CyberAccessProgram) and for provider-advertised model
// catalog metadata (ModelAccessPrograms.Cyber). The app-server provider
// enforces authorization and model restrictions. Runtime turn-selection support
// is proved for a direct native Linux app-server executable.
type CyberAccessProgram string

const (
	CyberAccessProgramStandard     CyberAccessProgram = "standard"
	CyberAccessProgramDaybreakBlue CyberAccessProgram = "daybreakBlue"
	CyberAccessProgramDaybreakRed  CyberAccessProgram = "daybreakRed"
)
