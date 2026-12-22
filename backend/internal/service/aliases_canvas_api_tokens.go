package service

import "yingce/backend/internal/app"

type (
	CanvasOperation           = app.CanvasOperation
	CanvasAPITokenView        = app.CanvasAPITokenView
	CanvasAPITokenCreated     = app.CanvasAPITokenCreated
	CanvasAPITokenCreateInput = app.CanvasAPITokenCreateInput
)

const (
	CanvasAPITokenPrefix         = app.CanvasAPITokenPrefix
	CanvasAPIScopeCanvasRead    = app.CanvasAPIScopeCanvasRead
	CanvasAPIScopeCanvasWrite   = app.CanvasAPIScopeCanvasWrite
	CanvasAPIScopeMediaGenerate = app.CanvasAPIScopeMediaGenerate
	CanvasAPIScopeTaskRead      = app.CanvasAPIScopeTaskRead
)

var CanvasAPITokenAllows = app.CanvasAPITokenAllows