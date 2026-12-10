package ui

import (
	"gioui.org/layout"
)

type legalPage struct {
	title, lede string
	sections    [][2]string
}

var legalPages = map[string]legalPage{
	"privacy": {"Privacy Policy", "Movio is a local-first media discovery app. Your library data stays on this device.", [][2]string{
		{"What is stored", "Your watchlist, playlists, playback progress, profiles and settings are saved in a file on this PC. Movio does not upload that data to a server."},
		{"Network requests", "When you open a title or start playback, Movio requests catalog metadata and stream information from the sources configured in Settings. Those providers may see your IP address and ordinary request metadata, and their own privacy policies apply."},
		{"No ads or analytics", "Movio does not include ad SDKs, trackers, or analytics. Metadata providers such as Stremio Cinemeta may log requests made on their behalf."},
		{"Your controls", "You can remove sources in Settings, switch or delete profiles, and clear all local data at any time."}}},
	"terms": {"Terms of Service", "By using Movio you agree to use it only as a media discovery and playback interface.", [][2]string{
		{"No hosted media", "Movio does not host, upload, or store movies, series, anime, or torrent files. Playback links are supplied by third-party sources you add."},
		{"Availability", "Sources can appear, change, expire, or disappear without notice. Movio cannot guarantee that a listed stream will work, that metadata is accurate, or that any provider will remain available."},
		{"Your responsibility", "You are responsible for complying with copyright law, local regulations, and the terms of any third-party source you use. Do not use Movio to access content you do not have the right to view."},
		{"Third-party services", "External providers and metadata services are independent of Movio. Their terms, privacy policies, and availability govern their services."}}},
	"dmca": {"DMCA & Copyright Notice", "Movio respects intellectual property rights and does not host or store media files.", [][2]string{
		{"Open internet sources", "Catalog metadata and stream links come from publicly available sources and from providers configured by the user. Movio only displays and organizes links; it does not copy or serve the media itself."},
		{"Submitting a notice", "If you believe a listed link points to content that infringes your rights, send a notice through the contact channel published by the operator of this Movio instance, including your contact details and identification of the copyrighted work."},
		{"Review and action", "We may remove or disable access to a link we control after reviewing a valid notice. Content hosted by a third party should also be reported directly to that host or provider."},
		{"Not legal advice", "This page is an informational notice, not legal advice."}}},
}

func (a *App) pageLegal(gtx C) D {
	a.mu.Lock()
	id := a.cur.id
	a.mu.Unlock()
	p, ok := legalPages[id]
	if !ok {
		return D{}
	}
	a.page.Axis = layout.Vertical
	return a.page.Layout(gtx, 2+len(p.sections), func(gtx C, i int) D {
		switch {
		case i == 0:
			return a.pageHeader(gtx, p.title)
		case i == 1:
			return inset(gtx, a.pad(gtx), 0, a.pad(gtx), 10, func(gtx C) D { return a.label(gtx, 16, cMut, p.lede, false, 4) })
		}
		s := p.sections[i-2]
		return inset(gtx, a.pad(gtx), 8, a.pad(gtx), 8, func(gtx C) D {
			gtx.Constraints.Max.X = dp(gtx, 820)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.label(gtx, 18, cInk, s[0], true, 1) }),
				layout.Rigid(func(gtx C) D {
					return inset(gtx, 0, 4, 0, 0, func(gtx C) D { return a.label(gtx, 15, cMut, s[1], false, 8) })
				}))
		})
	})
}
