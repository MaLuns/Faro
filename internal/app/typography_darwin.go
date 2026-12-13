package app

import (
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

func init() {
	mygo.App.WhenReady(func() {
		// Match antialiased web text without CoreText's extra stroke darkening.
		// Registration is process-local and respects explicit user defaults.
		defaults := objc.ID(objc.GetClass("NSUserDefaults")).Send(objc.RegisterName("standardUserDefaults"))
		key := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), "AppleFontSmoothing")
		off := objc.ID(objc.GetClass("NSNumber")).Send(objc.RegisterName("numberWithInt:"), int32(0))
		values := objc.ID(objc.GetClass("NSDictionary")).Send(objc.RegisterName("dictionaryWithObject:forKey:"), off, key)
		defaults.Send(objc.RegisterName("registerDefaults:"), values)
	})
}
