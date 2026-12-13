-- # Std:Js — Generic JavaScript FFI primitives (browser-only)
--
-- Provides low-level interop with JavaScript values via an opaque JsRef type.
-- In compiled JS output, JsRef is just a raw JS value (no handle table).
-- The JS backend implements these functions itself, so there is no Js.mjs.

import Std:Result (Result, Ok, Err)


-- # JsRef type

-- | Opaque reference to a JavaScript value.
export external type JsRef


-- # Global access

-- | Look up a global variable by name (e.g., "document", "console").
export external jsGlobal : String -> Result JsRef String


-- # Property access

-- | Get a property from a JS object by name.
export external jsGet : String -> JsRef -> Result JsRef String

-- | Set a property on a JS object.
export external jsSet : String -> JsRef -> JsRef -> Result () String


-- # Method calls and constructors

-- | Call a method on a JS object with arguments.
export external jsCall : String -> List JsRef -> JsRef -> Result JsRef String

-- | Invoke a global constructor with `new` (e.g., `jsNew "Date" []`).
export external jsNew : String -> List JsRef -> Result JsRef String


-- # Callbacks

-- | Wrap a Rex function as a JS callback.
-- The callback receives the first JS argument (or null if none).
export external jsCallback : (JsRef -> msg) -> JsRef


-- # Conversion to JsRef

-- | Convert a Rex String to a JsRef.
export external jsFromString : String -> JsRef

-- | Convert a Rex Int to a JsRef.
export external jsFromInt : Int -> JsRef

-- | Convert a Rex Float to a JsRef.
export external jsFromFloat : Float -> JsRef

-- | Convert a Rex Bool to a JsRef.
export external jsFromBool : Bool -> JsRef


-- # Conversion from JsRef

-- | Extract a String from a JsRef.
export external jsToString : JsRef -> Result String String

-- | Extract an Int from a JsRef.
export external jsToInt : JsRef -> Result Int String

-- | Extract a Float from a JsRef.
export external jsToFloat : JsRef -> Result Float String

-- | Extract a Bool from a JsRef.
export external jsToBool : JsRef -> Result Bool String


-- # Constants

-- | JavaScript `null`.
export external jsNull : JsRef
