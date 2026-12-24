package preview

import (
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// MarkdownPreviewProps contains one parsed Markdown document and its native actions.
type MarkdownPreviewProps struct {
	ID                    string
	Document              woxcomponent.MarkdownDocument
	Width                 float32
	Height                float32
	InitialOffset         float32
	Theme                 woxcomponent.Theme
	Window                *woxui.Window
	ImageScale            float32
	ImageRevision         uint64
	ResolveImage          func(source string) (*woxui.Image, string)
	ImageDownloading      func(source string) bool
	DownloadingImageLabel string
	EnlargeImageLabel     string
	ReleaseImage          func(source string)
	OnOpenImage           func(source string)
	OnOpenLink            func(target string)
}

type markdownPreviewBoundaryProps struct {
	id                    string
	documentRevision      uint64
	width                 float32
	theme                 woxcomponent.ControlTheme
	window                *woxui.Window
	fontFamily            string
	imageScale            float32
	imageRevision         uint64
	downloadingImageLabel string
	enlargeImageLabel     string
	hasResolveImage       bool
	hasImageDownloading   bool
	hasReleaseImage       bool
	hasOpenImage          bool
	hasOpenLink           bool
	document              woxcomponent.MarkdownDocument              `boundary:"stable"`
	resolveImage          func(source string) (*woxui.Image, string) `boundary:"stable"`
	imageDownloading      func(source string) bool                   `boundary:"stable"`
	releaseImage          func(source string)                        `boundary:"stable"`
	onOpenImage           func(source string)                        `boundary:"stable"`
	onOpenLink            func(target string)                        `boundary:"stable"`
}

func (p markdownPreviewBoundaryProps) Equal(other markdownPreviewBoundaryProps) bool {
	return p.id == other.id &&
		p.documentRevision == other.documentRevision &&
		p.width == other.width &&
		p.window == other.window &&
		p.fontFamily == other.fontFamily &&
		p.imageScale == other.imageScale &&
		p.imageRevision == other.imageRevision &&
		p.downloadingImageLabel == other.downloadingImageLabel &&
		p.enlargeImageLabel == other.enlargeImageLabel &&
		p.hasResolveImage == other.hasResolveImage &&
		p.hasImageDownloading == other.hasImageDownloading &&
		p.hasReleaseImage == other.hasReleaseImage &&
		p.hasOpenImage == other.hasOpenImage &&
		p.hasOpenLink == other.hasOpenLink &&
		p.theme == other.theme
}

// MarkdownPreviewView places the shared Markdown component in the generic preview scroller.
func MarkdownPreviewView(props MarkdownPreviewProps) woxwidget.Widget {
	innerWidth := max(float32(0), props.Width-40)
	innerHeight := max(float32(0), props.Height-40)
	var content woxwidget.Widget
	if props.Document.Revision() != 0 && (!props.Document.HasImages() || props.ResolveImage == nil || props.ImageRevision != 0) {
		fontFamily := ""
		if props.Window != nil {
			fontFamily = props.Window.FontFamily()
		}
		boundaryProps := markdownPreviewBoundaryProps{
			id:                    props.ID,
			documentRevision:      props.Document.Revision(),
			width:                 innerWidth,
			theme:                 props.Theme.Controls,
			window:                props.Window,
			fontFamily:            fontFamily,
			imageScale:            props.ImageScale,
			imageRevision:         props.ImageRevision,
			downloadingImageLabel: props.DownloadingImageLabel,
			enlargeImageLabel:     props.EnlargeImageLabel,
			hasResolveImage:       props.ResolveImage != nil,
			hasImageDownloading:   props.ImageDownloading != nil,
			hasReleaseImage:       props.ReleaseImage != nil,
			hasOpenImage:          props.OnOpenImage != nil,
			hasOpenLink:           props.OnOpenLink != nil,
			document:              props.Document,
			resolveImage:          props.ResolveImage,
			imageDownloading:      props.ImageDownloading,
			releaseImage:          props.ReleaseImage,
			onOpenImage:           props.OnOpenImage,
			onOpenLink:            props.OnOpenLink,
		}
		content = woxwidget.Boundary[markdownPreviewBoundaryProps]{
			Key:   woxwidget.Key("markdown-content-" + props.ID),
			Label: "markdown-preview",
			Props: boundaryProps,
			Build: func(p markdownPreviewBoundaryProps) woxwidget.Widget {
				return woxcomponent.WoxMarkdown(woxcomponent.MarkdownProps{
					ID: p.id, Document: p.document, Width: p.width, Theme: p.theme, Window: p.window, StyleLinkedTitle: true,
					ResolveImage: p.resolveImage, ImageDownloading: p.imageDownloading, DownloadingImageLabel: p.downloadingImageLabel, EnlargeImageLabel: p.enlargeImageLabel,
					ReleaseImage: p.releaseImage, OnOpenImage: p.onOpenImage, OnOpenLink: p.onOpenLink,
				})
			},
		}
	} else {
		content = woxcomponent.WoxMarkdown(woxcomponent.MarkdownProps{
			ID: props.ID, Document: props.Document, Width: innerWidth, Theme: props.Theme.Controls, Window: props.Window, StyleLinkedTitle: true,
			ResolveImage: props.ResolveImage, ImageDownloading: props.ImageDownloading, DownloadingImageLabel: props.DownloadingImageLabel, EnlargeImageLabel: props.EnlargeImageLabel,
			ReleaseImage: props.ReleaseImage, OnOpenImage: props.OnOpenImage, OnOpenLink: props.OnOpenLink,
		})
	}
	return woxwidget.Container{
		Width: props.Width, Height: props.Height, Padding: woxwidget.UniformInsets(20),
		Child: woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
			Key: woxwidget.Key("markdown-scroll-" + props.ID), Offset: props.InitialOffset,
			Width: innerWidth, Height: innerHeight, Content: content,
			Theme: props.Theme.Controls, ThumbColor: props.Theme.PreviewText,
		}),
	}
}
