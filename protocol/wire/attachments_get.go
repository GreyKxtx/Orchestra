package wire

// AttachmentsGetParams names a picture kept under .orchestra/attachments: the
// path as an event or a chat row gave it. (ProtocolVersion 29.)
type AttachmentsGetParams struct {
	Path string `json:"path"`
}

// AttachmentsGetResult is the picture: its type as the content says, and the
// bytes in base64.
type AttachmentsGetResult struct {
	MIME string `json:"mime"`
	Data string `json:"data"`
}
