package jsonformatfeature

import "github.com/egoist/mygo/ui"

// Embedded monochrome SVG icons inheriting theme colors via currentColor.
var (
	expandAllIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<path d="M5 5.4L8 2.4L11 5.4" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/>` +
			`<path d="M5 10.6L8 13.6L11 10.6" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/>` +
			`<path d="M3 8H13" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>` +
			`</svg>`,
	))
	collapseAllIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<path d="M5 2.4L8 5.4L11 2.4" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/>` +
			`<path d="M5 13.6L8 10.6L11 13.6" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/>` +
			`<path d="M3 8H13" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>` +
			`</svg>`,
	))
	copyIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<rect x="5.5" y="5.5" width="7.8" height="7.8" rx="1.5" stroke="currentColor" stroke-width="1.4"/>` +
			`<path d="M10.5 5.5V3.9C10.5 3.18 9.92 2.6 9.2 2.6H3.9C3.18 2.6 2.6 3.18 2.6 3.9V9.2C2.6 9.92 3.18 10.5 3.9 10.5H5.5" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>` +
			`</svg>`,
	))
	trashIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<path d="M2.8 4.4H13.2" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>` +
			`<path d="M6 4.4V3.1C6 2.66 6.36 2.3 6.8 2.3H9.2C9.64 2.3 10 2.66 10 3.1V4.4" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/>` +
			`<path d="M4.2 4.4L4.8 12.6C4.85 13.22 5.37 13.7 6 13.7H10C10.63 13.7 11.15 13.22 11.2 12.6L11.8 4.4" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/>` +
			`<path d="M6.7 7.1V11.1M9.3 7.1V11.1" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>` +
			`</svg>`,
	))
	searchIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<circle cx="7.2" cy="7.2" r="4.5" stroke="currentColor" stroke-width="1.4"/>` +
			`<path d="M10.6 10.6L13.6 13.6" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>` +
			`</svg>`,
	))
	panelLeftIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<rect x="2.2" y="2.8" width="11.6" height="10.4" rx="1.6" stroke="currentColor" stroke-width="1.4"/>` +
			`<path d="M6.2 2.8V13.2" stroke="currentColor" stroke-width="1.4"/>` +
			`</svg>`,
	))
	chevronUpIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<path d="M4.2 9.8L8 6L11.8 9.8" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/>` +
			`</svg>`,
	))
	chevronDownIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<path d="M4.2 6.2L8 10L11.8 6.2" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/>` +
			`</svg>`,
	))
	closeIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<path d="M4.5 4.5L11.5 11.5M11.5 4.5L4.5 11.5" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>` +
			`</svg>`,
	))
)
