// Package i18n holds the user interface texts. The language follows the
// Windows display language; English is the fallback.
package i18n

// Text is the set of user interface texts in one language.
type Text struct {
	PowerReason      string // shown by `powercfg /requests`
	PowerRequestFail string // followed by the error

	KeepOn      string
	KeepOnInfo  string // %s: elapsed time hh:mm:ss
	KeepOff     string
	KeepOffInfo string
	Start       string
	Stop        string

	FlashOn          string
	FlashPaused      string
	FlashUnavailable string
	FlashInfoMuted   string
	FlashInfoAlways  string
	FlashInfoPaused  string
	FlashInfoNoAudio string // %s: log file name
	Device           string // %s: device name
	NoDevice         string
	FlashAlways      string
	TestFlash        string
	Pause            string
	Resume           string

	SnapOn          string // %s: profile, for example "60 / 40"
	SnapUnavailable string
	SnapInfo        string
	SnapInfoFail    string // %s: log file name
	RatioCue        string
	Add             string
	Remove          string
	RatioInvalid    string

	// Notification icon: tooltip and menu.
	TrayLine         string // %s: label, %s: state
	StateOn          string
	StateOff         string
	StatePaused      string
	StateUnavailable string
	Open             string
	KeepAwake        string
	PauseFlashAlert  string
	Quit             string
}

var english = Text{
	PowerReason:      "Tools: sleep prevented at the user's request",
	PowerRequestFail: "Cannot create the Windows power request:",

	KeepOn:      "Keep awake on",
	KeepOnInfo:  "On for %s. Teams stays available.\nAutomatic lock suspended: press Win+L when you leave.",
	KeepOff:     "Keep awake off",
	KeepOffInfo: "Windows applies its usual sleep and lock settings.",
	Start:       "Start",
	Stop:        "Stop",

	FlashOn:          "FlashAlert on",
	FlashPaused:      "FlashAlert paused",
	FlashUnavailable: "FlashAlert unavailable",
	FlashInfoMuted:   "The screen edges blink when a sound starts, while the sound is muted.",
	FlashInfoAlways:  "The screen edges blink when a sound starts.",
	FlashInfoPaused:  "No flash until you resume.",
	FlashInfoNoAudio: "The sound output cannot be read: see %s next to tools.exe.",
	Device:           "Device: %s",
	NoDevice:         "No audio output device.",
	FlashAlways:      "Flash even when the sound is on",
	TestFlash:        "Test the flash",
	Pause:            "Pause",
	Resume:           "Resume",

	SnapOn:          "Snap %s",
	SnapUnavailable: "Snap unavailable",
	SnapInfo:        "Drag a window to the left or right edge of the screen, or click the right button while you drag it. Win+Left and Win+Right also work.",
	SnapInfoFail:    "Windows refused the window events: see %s next to tools.exe.",
	RatioCue:        "left %",
	Add:             "Add",
	Remove:          "Remove the profile",
	RatioInvalid:    "Ratio: whole number from 10 to 90 (width of the left zone, in percent).",

	TrayLine:         "%s: %s",
	StateOn:          "on",
	StateOff:         "off",
	StatePaused:      "paused",
	StateUnavailable: "unavailable",
	Open:             "Open Tools",
	KeepAwake:        "Keep awake",
	PauseFlashAlert:  "Pause FlashAlert",
	Quit:             "Quit",
}

var french = Text{
	PowerReason:      "Tools : veille empêchée à la demande de l'utilisateur",
	PowerRequestFail: "Impossible de créer la demande d'alimentation Windows :",

	KeepOn:      "Maintien éveillé actif",
	KeepOnInfo:  "Actif depuis %s. Teams reste disponible.\nVerrouillage automatique suspendu : Win+L en partant.",
	KeepOff:     "Maintien éveillé arrêté",
	KeepOffInfo: "Windows applique ses réglages habituels de veille et de verrouillage.",
	Start:       "Démarrer",
	Stop:        "Arrêter",

	FlashOn:          "FlashAlert actif",
	FlashPaused:      "FlashAlert en pause",
	FlashUnavailable: "FlashAlert indisponible",
	FlashInfoMuted:   "Les bords des écrans clignotent au début de chaque son, quand le son est coupé.",
	FlashInfoAlways:  "Les bords des écrans clignotent au début de chaque son.",
	FlashInfoPaused:  "Aucun flash jusqu'à la reprise.",
	FlashInfoNoAudio: "Le son ne peut pas être lu : voir %s à côté de tools.exe.",
	Device:           "Périphérique suivi : %s",
	NoDevice:         "Aucun périphérique de sortie audio.",
	FlashAlways:      "Flasher même avec le son actif",
	TestFlash:        "Tester le flash",
	Pause:            "Pause",
	Resume:           "Reprendre",

	SnapOn:          "Snap %s",
	SnapUnavailable: "Snap indisponible",
	SnapInfo:        "Amenez une fenêtre au bord gauche ou droit de l'écran, ou cliquez du bouton droit pendant le déplacement. Win+Gauche et Win+Droite aussi.",
	SnapInfoFail:    "Windows a refusé le suivi des fenêtres : voir %s à côté de tools.exe.",
	RatioCue:        "% à gauche",
	Add:             "Ajouter",
	Remove:          "Supprimer le profil",
	RatioInvalid:    "Ratio : nombre entier de 10 à 90 (largeur de la zone gauche, en pourcentage).",

	TrayLine:         "%s : %s",
	StateOn:          "actif",
	StateOff:         "arrêté",
	StatePaused:      "en pause",
	StateUnavailable: "indisponible",
	Open:             "Ouvrir Tools",
	KeepAwake:        "Maintien éveillé",
	PauseFlashAlert:  "FlashAlert en pause",
	Quit:             "Quitter",
}

// For returns the texts for a Windows language identifier (LANGID). Only the
// primary language counts: every French locale gets French.
func For(langID uint16) *Text {
	switch langID & 0x3FF {
	case 0x0C: // LANG_FRENCH
		return &french
	default:
		return &english
	}
}
