package platform

// PersonalApp is a personal-data app whose folder exists: which app and
// where. Only that the folder is there is known: nothing in it is opened,
// listed or read. It lives in memory for the review that found it and is
// never written to a data file.
type PersonalApp struct {
	// App is the app's code (agentdirs.AppSignal, …).
	App string
	// Path is the folder, as the app's documentation places it.
	Path string
}
