package maa

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// Recognition defines a node's recognition using the pipeline v2 type/param object format.
// Known types decode to their typed parameters. Unrecognized type names —
// including the lowercase aliases the native parser accepts, such as "ocr" —
// retain their parameter JSON as *RawRecognitionParam; this does not establish
// native support. Unknown fields outside param, and unmodeled fields of known
// parameters, are not retained. Like the native parser, a recognition object
// without a param key reads its parameters from the whole object.
type Recognition struct {
	// Type specifies the recognition algorithm type.
	Type RecognitionType `json:"type,omitempty"`
	// Param specifies the recognition parameters.
	// A nil Param omits param when encoding. For unknown types, an explicit JSON null is retained.
	// When decoding, an absent "param" reads parameters from the whole
	// recognition object, so flat fields are preserved instead of lost.
	Param RecognitionParam `json:"param,omitempty"`
}

// UnmarshalJSON decodes a pipeline v2 recognition. Errors in known parameter types
// are returned without falling back to raw JSON. On error the recognition is unchanged.
// When "param" is absent, parameters are decoded from the whole recognition
// object, matching the native parser, so flat fields such as
// {"type":"ColorMatch","lower":...} are preserved instead of silently lost.
func (nr *Recognition) UnmarshalJSON(data []byte) error {
	var raw struct {
		Type  RecognitionType `json:"type,omitempty"`
		Param json.RawMessage `json:"param,omitempty"`
	}
	if err := unmarshalJSON(data, &raw); err != nil {
		return err
	}

	paramData := raw.Param
	if len(paramData) == 0 {
		paramData = data
	}
	param, err := decodeRecognitionParam(raw.Type, paramData)
	if err != nil {
		return err
	}
	*nr = Recognition{Type: raw.Type, Param: param}
	return nil
}

func decodeRecognitionParam(recognitionType RecognitionType, data []byte) (RecognitionParam, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var param RecognitionParam
	switch recognitionType {
	case RecognitionTypeDirectHit, "":
		param = &DirectHitParam{}
	case RecognitionTypeTemplateMatch:
		param = &TemplateMatchParam{}
	case RecognitionTypeFeatureMatch:
		param = &FeatureMatchParam{}
	case RecognitionTypeColorMatch:
		param = &ColorMatchParam{}
	case RecognitionTypeOCR:
		param = &OCRParam{}
	case RecognitionTypeNeuralNetworkClassify:
		param = &NeuralNetworkClassifyParam{}
	case RecognitionTypeNeuralNetworkDetect:
		param = &NeuralNetworkDetectParam{}
	case RecognitionTypeAnd:
		param = &AndRecognitionParam{}
	case RecognitionTypeOr:
		param = &OrRecognitionParam{}
	case RecognitionTypeCustom:
		param = &CustomRecognitionParam{}
	default:
		param = new(RawRecognitionParam)
	}

	if _, raw := param.(*RawRecognitionParam); !raw && bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return nil, nil
	}
	if err := unmarshalJSON(data, param); err != nil {
		return nil, err
	}
	return param, nil
}

// SetBoxIndex sets which sub-recognition result's box to use as the final box.
// Only effective when the recognition type is And. The native parser requires
// 0 <= idx < len(all_of) and fails to load the node otherwise.
func (nr *Recognition) SetBoxIndex(idx int) *Recognition {
	if p, ok := nr.Param.(*AndRecognitionParam); ok {
		p.BoxIndex = idx
	}
	return nr
}

// RecognitionType names a pipeline v2 recognition. Constants identify the types
// modeled by this package; other names may be used with RawRecognitionParam if the native library supports them.
type RecognitionType string

// Recognition algorithm type names used by the pipeline v2 protocol.
const (
	RecognitionTypeDirectHit             RecognitionType = "DirectHit"
	RecognitionTypeTemplateMatch         RecognitionType = "TemplateMatch"
	RecognitionTypeFeatureMatch          RecognitionType = "FeatureMatch"
	RecognitionTypeColorMatch            RecognitionType = "ColorMatch"
	RecognitionTypeOCR                   RecognitionType = "OCR"
	RecognitionTypeNeuralNetworkClassify RecognitionType = "NeuralNetworkClassify"
	RecognitionTypeNeuralNetworkDetect   RecognitionType = "NeuralNetworkDetect"
	RecognitionTypeAnd                   RecognitionType = "And"
	RecognitionTypeOr                    RecognitionType = "Or"
	RecognitionTypeCustom                RecognitionType = "Custom"
)

// RecognitionParam is the interface for typed recognition parameters and RawRecognitionParam.
// Builders and decoders do not validate protocol constraints such as threshold
// ranges, list-length agreements, or required fields; the native parser
// rejects invalid combinations when the pipeline is posted.
type RecognitionParam interface {
	isRecognitionParam()
}

// OrderBy defines the ordering options for recognition results.
// Different recognition types support different subsets of these values; the
// per-type OrderBy constants declare the values each parser accepts. The
// native parser also reads the "order" key as an alias for "order_by" and
// accepts all-lowercase spellings and "Default" (the default ordering); this
// model only uses the canonical key, and values pass through unchanged.
type OrderBy string

// Result ordering options shared across recognition types.
const (
	OrderByHorizontal OrderBy = "Horizontal"
	OrderByVertical   OrderBy = "Vertical"
	OrderByScore      OrderBy = "Score"
	OrderByArea       OrderBy = "Area"
	OrderByLength     OrderBy = "Length"
	OrderByRandom     OrderBy = "Random"
	OrderByExpected   OrderBy = "Expected"
)

// DirectHitParam defines parameters for direct hit recognition.
// It performs no image matching and uses the first resolved ROI as its result box.
// Recognition fails if the ROI cannot be resolved, for example an unavailable node reference.
type DirectHitParam struct {
	// ROI specifies the region to return. The zero value inherits the existing ROI or defaults to the whole image.
	ROI Target `json:"roi,omitzero"`
	// ROIOffset specifies an offset applied to the ROI.
	// Nil inherits the existing/default offset; a pointer to a zero Rect clears it explicitly.
	ROIOffset *Rect `json:"roi_offset,omitempty"`
}

func (n DirectHitParam) isRecognitionParam() {}

// RecDirectHit creates a DirectHit recognition with the default ROI, without image matching.
// To choose an ROI, set the returned recognition's Param to a DirectHitParam.
func RecDirectHit() *Recognition {
	return &Recognition{
		Type:  RecognitionTypeDirectHit,
		Param: &DirectHitParam{},
	}
}

// TemplateMatchOrderBy defines the ordering options for template matching results.
type TemplateMatchOrderBy OrderBy

// Template match result ordering options the native parser accepts:
// Horizontal, Vertical, Score, and Random.
const (
	TemplateMatchOrderByHorizontal = TemplateMatchOrderBy(OrderByHorizontal)
	TemplateMatchOrderByVertical   = TemplateMatchOrderBy(OrderByVertical)
	TemplateMatchOrderByScore      = TemplateMatchOrderBy(OrderByScore)
	TemplateMatchOrderByRandom     = TemplateMatchOrderBy(OrderByRandom)
)

// TemplateMatchMethod defines the template matching algorithm (cv::TemplateMatchModes).
type TemplateMatchMethod int

// Template matching algorithms. The native parser forwards any integer to
// OpenCV; adding 10000 to a method inverts its score, so the inverted
// SQDIFF_NORMED is 10001. Default: 5 (CCOEFF_NORMED).
const (
	TemplateMatchMethodSQDIFF_NORMED          TemplateMatchMethod = 1     // Normalized squared difference
	TemplateMatchMethodSQDIFF_NORMED_Inverted TemplateMatchMethod = 10001 // Normalized squared difference (Inverted)
	TemplateMatchMethodCCORR_NORMED           TemplateMatchMethod = 3     // Normalized cross correlation
	TemplateMatchMethodCCOEFF_NORMED          TemplateMatchMethod = 5     // Normalized correlation coefficient (default, most accurate)
)

// TemplateMatchParam defines parameters for template matching recognition.
type TemplateMatchParam struct {
	// ROI specifies the region of interest for recognition.
	ROI Target `json:"roi,omitzero"`
	// ROIOffset specifies an offset applied to ROI. The zero value is omitted
	// to inherit the existing/default offset; an explicit zero offset cannot
	// be expressed with this value-type field.
	ROIOffset Rect `json:"roi_offset,omitzero"`
	// Template specifies the template image paths. Required.
	// JSON input may be a single string or an array of strings; a scalar
	// normalizes to a one-element list. Nil is omitted to inherit the
	// existing/default templates; an empty non-nil list clears them.
	Template StringList `json:"template,omitzero"`
	// Threshold specifies the matching threshold [0-1.0]. Default: 0.7.
	// JSON input may be a number or an array of numbers; a scalar normalizes
	// to a one-element list. Nil is omitted to inherit the existing/default
	// thresholds; an empty non-nil list clears them (matching fails at run
	// time when templates or thresholds are empty).
	Threshold []float64 `json:"threshold,omitzero"`
	// OrderBy specifies how results are sorted. Default: Horizontal. Options: Horizontal | Vertical | Score | Random.
	OrderBy TemplateMatchOrderBy `json:"order_by,omitempty"`
	// Index specifies which match to select from results.
	Index int `json:"index,omitempty"`
	// Method specifies the matching algorithm: 1 (SQDIFF_NORMED), 3 (CCORR_NORMED),
	// 5 (CCOEFF_NORMED, default), or 10001 (inverted SQDIFF_NORMED).
	Method TemplateMatchMethod `json:"method,omitempty"`
	// GreenMask enables green color masking for transparent areas.
	GreenMask bool `json:"green_mask,omitempty"`
}

func (n TemplateMatchParam) isRecognitionParam() {}

// RecTemplateMatch creates a TemplateMatch recognition with the given parameters.
func RecTemplateMatch(p TemplateMatchParam) *Recognition {
	param := p
	param.Template = slices.Clone(p.Template)
	param.Threshold = slices.Clone(p.Threshold)
	return &Recognition{
		Type:  RecognitionTypeTemplateMatch,
		Param: &param,
	}
}

// UnmarshalJSON normalizes a scalar template and a scalar threshold to
// one-element lists. Invalid parameter values leave the receiver unchanged.
func (p *TemplateMatchParam) UnmarshalJSON(data []byte) error {
	raw := struct {
		ROI       Target                  `json:"roi,omitzero"`
		ROIOffset Rect                    `json:"roi_offset,omitzero"`
		Template  StringList              `json:"template,omitzero"`
		Threshold templateMatchThresholds `json:"threshold,omitzero"`
		OrderBy   TemplateMatchOrderBy    `json:"order_by,omitempty"`
		Index     int                     `json:"index,omitempty"`
		Method    TemplateMatchMethod     `json:"method,omitempty"`
		GreenMask bool                    `json:"green_mask,omitempty"`
	}{
		ROI:       p.ROI,
		ROIOffset: p.ROIOffset,
		Template:  slices.Clone(p.Template),
		Threshold: templateMatchThresholds(slices.Clone(p.Threshold)),
		OrderBy:   p.OrderBy,
		Index:     p.Index,
		Method:    p.Method,
		GreenMask: p.GreenMask,
	}
	if err := unmarshalJSON(data, &raw); err != nil {
		return err
	}
	*p = TemplateMatchParam{
		ROI:       raw.ROI,
		ROIOffset: raw.ROIOffset,
		Template:  raw.Template,
		Threshold: []float64(raw.Threshold),
		OrderBy:   raw.OrderBy,
		Index:     raw.Index,
		Method:    raw.Method,
		GreenMask: raw.GreenMask,
	}
	return nil
}

type templateMatchThresholds []float64

// UnmarshalJSON accepts a JSON number or an array of numbers and normalizes
// a scalar to a one-element list. Invalid input, including null items,
// leaves the receiver unchanged.
func (t *templateMatchThresholds) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	var values []*float64
	if len(data) > 0 && data[0] == '[' {
		if err := unmarshalJSON(data, &values); err != nil {
			return err
		}
	} else {
		var value *float64
		if err := unmarshalJSON(data, &value); err != nil {
			return err
		}
		values = []*float64{value}
	}
	thresholds := make(templateMatchThresholds, len(values))
	for i, value := range values {
		if value == nil {
			return errors.New("template match threshold must contain only numbers")
		}
		thresholds[i] = *value
	}
	*t = thresholds
	return nil
}

// FeatureMatchOrderBy defines the ordering options for feature matching results.
type FeatureMatchOrderBy OrderBy

// Feature match result ordering options the native parser accepts:
// Horizontal, Vertical, Score, Area, and Random.
const (
	FeatureMatchOrderByHorizontal = FeatureMatchOrderBy(OrderByHorizontal)
	FeatureMatchOrderByVertical   = FeatureMatchOrderBy(OrderByVertical)
	FeatureMatchOrderByScore      = FeatureMatchOrderBy(OrderByScore)
	FeatureMatchOrderByArea       = FeatureMatchOrderBy(OrderByArea)
	FeatureMatchOrderByRandom     = FeatureMatchOrderBy(OrderByRandom)
)

// FeatureMatchDetector defines the feature detection algorithms.
type FeatureMatchDetector string

// Feature detection algorithms. The native parser accepts the CamelCase and
// all-lowercase spellings of these names, plus "Default" (keep the existing
// detector) and "SURF", which fails node load on builds without OpenCV
// xfeatures2d. Default: SIFT.
const (
	FeatureMatchMethodSIFT  FeatureMatchDetector = "SIFT"  // Scale-Invariant Feature Transform (default, most accurate)
	FeatureMatchMethodKAZE  FeatureMatchDetector = "KAZE"  // KAZE features
	FeatureMatchMethodAKAZE FeatureMatchDetector = "AKAZE" // Accelerated KAZE
	FeatureMatchMethodBRISK FeatureMatchDetector = "BRISK" // Binary Robust Invariant Scalable Keypoints (fast)
	FeatureMatchMethodORB   FeatureMatchDetector = "ORB"   // Oriented FAST and Rotated BRIEF (fast)
	FeatureMatchMethodSURF  FeatureMatchDetector = "SURF"  // Speeded-Up Robust Features; requires OpenCV xfeatures2d
)

// FeatureMatchParam defines parameters for feature matching recognition.
type FeatureMatchParam struct {
	// ROI specifies the region of interest for recognition.
	ROI Target `json:"roi,omitzero"`
	// ROIOffset specifies an offset applied to ROI. The zero value is omitted
	// to inherit the existing/default offset; an explicit zero offset cannot
	// be expressed with this value-type field.
	ROIOffset Rect `json:"roi_offset,omitzero"`
	// Template specifies the template image paths. Required.
	// JSON input may be a single string or an array of strings; a scalar
	// normalizes to a one-element list. Nil is omitted to inherit the
	// existing/default templates; an empty non-nil list clears them.
	Template StringList `json:"template,omitzero"`
	// Count specifies the minimum number of feature points required (threshold). Default: 4.
	Count int `json:"count,omitempty"`
	// OrderBy specifies how results are sorted. Default: Horizontal. Options: Horizontal | Vertical | Score | Area | Random.
	OrderBy FeatureMatchOrderBy `json:"order_by,omitempty"`
	// Index specifies which match to select from results.
	Index int `json:"index,omitempty"`
	// GreenMask enables green color masking for transparent areas.
	GreenMask bool `json:"green_mask,omitempty"`
	// Detector specifies the feature detector algorithm. Options: SIFT, KAZE,
	// AKAZE, BRISK, ORB, and SURF (requires an OpenCV build with xfeatures2d).
	// Default: SIFT.
	Detector FeatureMatchDetector `json:"detector,omitempty"`
	// Ratio specifies the matching ratio threshold [0-1.0]. Default: 0.6.
	Ratio float64 `json:"ratio,omitempty"`
}

func (n FeatureMatchParam) isRecognitionParam() {}

// RecFeatureMatch creates a FeatureMatch recognition with the given parameters.
// Feature matching provides better generalization with perspective and scale invariance.
func RecFeatureMatch(p FeatureMatchParam) *Recognition {
	param := p
	param.Template = slices.Clone(p.Template)
	return &Recognition{
		Type:  RecognitionTypeFeatureMatch,
		Param: &param,
	}
}

// ColorMatchMethod defines the color space for color matching (cv::ColorConversionCodes).
type ColorMatchMethod int

// Color spaces with the channel count each implies for the lower/upper
// bounds. Default: 4 (RGB).
const (
	ColorMatchMethodRGB  ColorMatchMethod = 4  // RGB color space, 3 channels (default)
	ColorMatchMethodHSV  ColorMatchMethod = 40 // HSV color space, 3 channels
	ColorMatchMethodGRAY ColorMatchMethod = 6  // Grayscale, 1 channel
)

// ColorMatchOrderBy defines the ordering options for color matching results.
type ColorMatchOrderBy OrderBy

// Color match result ordering options the native parser accepts: Horizontal,
// Vertical, Score, Area, and Random.
const (
	ColorMatchOrderByHorizontal = ColorMatchOrderBy(OrderByHorizontal)
	ColorMatchOrderByVertical   = ColorMatchOrderBy(OrderByVertical)
	ColorMatchOrderByScore      = ColorMatchOrderBy(OrderByScore)
	ColorMatchOrderByArea       = ColorMatchOrderBy(OrderByArea)
	ColorMatchOrderByRandom     = ColorMatchOrderBy(OrderByRandom)
)

// ColorMatchParam defines parameters for color matching recognition.
type ColorMatchParam struct {
	// ROI specifies the region of interest for recognition.
	ROI Target `json:"roi,omitzero"`
	// ROIOffset specifies an offset applied to ROI. The zero value is omitted
	// to inherit the existing/default offset; an explicit zero offset cannot
	// be expressed with this value-type field.
	ROIOffset Rect `json:"roi_offset,omitzero"`
	// Method specifies the color space. 4: RGB (default), 40: HSV, 6: GRAY.
	Method ColorMatchMethod `json:"method,omitempty"`
	// Lower specifies the color lower bounds. Required. Inner array length must match method channels.
	// JSON input may be a single flat row of channel values; a flat row
	// normalizes to one row.
	Lower [][]int `json:"lower,omitempty"`
	// Upper specifies the color upper bounds. Required. Inner array length must match method channels.
	// JSON input may be a single flat row of channel values; a flat row
	// normalizes to one row.
	Upper [][]int `json:"upper,omitempty"`
	// Count specifies the minimum pixel count required (threshold). Default: 1.
	Count int `json:"count,omitempty"`
	// OrderBy specifies how results are sorted. Default: Horizontal. Options: Horizontal | Vertical | Score | Area | Random.
	OrderBy ColorMatchOrderBy `json:"order_by,omitempty"`
	// Index specifies which match to select from results.
	Index int `json:"index,omitempty"`
	// Connected enables connected component analysis. Default: false.
	Connected bool `json:"connected,omitempty"`
}

// UnmarshalJSON normalizes the flat single-row lower/upper form to one row,
// matching the native parser. Omitted fields retain their existing values.
// On error the param is unchanged.
func (p *ColorMatchParam) UnmarshalJSON(data []byte) error {
	decoded := struct {
		ROI       Target            `json:"roi,omitzero"`
		ROIOffset Rect              `json:"roi_offset,omitzero"`
		Method    ColorMatchMethod  `json:"method,omitempty"`
		Lower     intRows           `json:"lower,omitempty"`
		Upper     intRows           `json:"upper,omitempty"`
		Count     int               `json:"count,omitempty"`
		OrderBy   ColorMatchOrderBy `json:"order_by,omitempty"`
		Index     int               `json:"index,omitempty"`
		Connected bool              `json:"connected,omitempty"`
	}{
		ROI:       p.ROI,
		ROIOffset: p.ROIOffset,
		Method:    p.Method,
		Lower:     clone2DInt(p.Lower),
		Upper:     clone2DInt(p.Upper),
		Count:     p.Count,
		OrderBy:   p.OrderBy,
		Index:     p.Index,
		Connected: p.Connected,
	}
	if err := unmarshalJSON(data, &decoded); err != nil {
		return err
	}
	*p = ColorMatchParam{
		ROI:       decoded.ROI,
		ROIOffset: decoded.ROIOffset,
		Method:    decoded.Method,
		Lower:     decoded.Lower,
		Upper:     decoded.Upper,
		Count:     decoded.Count,
		OrderBy:   decoded.OrderBy,
		Index:     decoded.Index,
		Connected: decoded.Connected,
	}
	return nil
}

// intRows decodes a list of integer rows, accepting a single flat row as a
// one-row list, matching the native parser's get_and_check_array_or_2darray.
type intRows [][]int

// UnmarshalJSON accepts a flat integer row or a list of integer rows.
// Null clears the list. On error the receiver is unchanged.
func (r *intRows) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*r = nil
		return nil
	}
	if trimmed[0] != '[' {
		return fmt.Errorf("color bounds must be an array of rows or a single row, got %s", trimmed)
	}
	var rows [][]int
	if err := unmarshalJSON(data, &rows); err == nil {
		*r = rows
		return nil
	}
	var flat []int
	if err := unmarshalJSON(data, &flat); err == nil {
		*r = intRows{flat}
		return nil
	}
	return fmt.Errorf("color bounds must be an array of rows or a single row, got %s", trimmed)
}

func (n ColorMatchParam) isRecognitionParam() {}

// clone2DInt returns a deep copy of s so the caller does not share backing arrays.
func clone2DInt(s [][]int) [][]int {
	if s == nil {
		return nil
	}
	out := make([][]int, len(s))
	for i := range s {
		out[i] = slices.Clone(s[i])
	}
	return out
}

// RecColorMatch creates a ColorMatch recognition with the given parameters.
func RecColorMatch(p ColorMatchParam) *Recognition {
	param := p
	param.Lower = clone2DInt(p.Lower)
	param.Upper = clone2DInt(p.Upper)
	return &Recognition{
		Type:  RecognitionTypeColorMatch,
		Param: &param,
	}
}

// OCROrderBy defines the ordering options for OCR results.
type OCROrderBy OrderBy

// OCR result ordering options the native parser accepts: Horizontal,
// Vertical, Area, Length, Random, and Expected. Expected orders results by
// their position in the Expected list, Length by matched text length.
const (
	OCROrderByHorizontal = OCROrderBy(OrderByHorizontal)
	OCROrderByVertical   = OCROrderBy(OrderByVertical)
	OCROrderByArea       = OCROrderBy(OrderByArea)
	OCROrderByLength     = OCROrderBy(OrderByLength)
	OCROrderByRandom     = OCROrderBy(OrderByRandom)
	OCROrderByExpected   = OCROrderBy(OrderByExpected)
)

// OCREngine selects the OCR implementation. Default uses PPOCR.
type OCREngine string

const (
	OCREngineDefault   OCREngine = "Default"
	OCREngineWeChatOCR OCREngine = "WeChatOCR"
)

// OCRParam defines parameters for OCR text recognition.
type OCRParam struct {
	Engine OCREngine `json:"engine,omitempty"`
	// Condition compares numeric regex captures, such as "$1 < $2".
	// A pointer to an empty string clears an inherited condition.
	Condition *string `json:"condition,omitempty"`
	// EmitZeroThreshold writes an explicit threshold of zero, allowing WeChatOCR
	// results with unknown confidence. By default a zero threshold is omitted.
	EmitZeroThreshold bool `json:"-"`

	// ROI specifies the region of interest for recognition.
	ROI Target `json:"roi,omitzero"`
	// ROIOffset specifies an offset applied to ROI. The zero value is omitted
	// to inherit the existing/default offset; an explicit zero offset cannot
	// be expressed with this value-type field.
	ROIOffset Rect `json:"roi_offset,omitzero"`
	// Expected specifies the expected text results, supports regex.
	// JSON input may be a single string or an array of strings.
	// Nil is omitted to inherit the existing/default value; an empty
	// non-nil list clears it.
	// The deprecated upstream "text" alias decodes into Expected when
	// "expected" is absent; encoding always uses "expected".
	Expected StringList `json:"expected,omitzero"`
	// Threshold specifies the model confidence threshold [0-1.0]. Default: 0.3.
	Threshold float64 `json:"-"`
	// Replace specifies text replacement rules for correcting OCR errors,
	// applied as regex replacements. JSON input may be a single
	// ["pattern","replacement"] pair; a single pair normalizes to a
	// one-pair list.
	Replace [][2]string `json:"replace,omitempty"`
	// OrderBy specifies how results are sorted. Default: Horizontal. Options: Horizontal | Vertical | Area | Length | Random | Expected.
	OrderBy OCROrderBy `json:"order_by,omitempty"`
	// Index specifies which match to select from results.
	Index int `json:"index,omitempty"`
	// OnlyRec enables recognition-only mode without detection (requires precise ROI). Default: false.
	OnlyRec bool `json:"only_rec,omitempty"`
	// Model specifies the model folder path relative to model/ocr directory.
	Model string `json:"model,omitempty"`
	// ColorFilter specifies a ColorMatch node name whose color parameters (method, lower, upper)
	// are used to binarize the image before OCR. Nodes with this field set will not participate in batch optimization.
	// Recognition fails at run time if the referenced node does not exist or is not a ColorMatch node.
	ColorFilter string `json:"color_filter,omitempty"`
}

func (n OCRParam) isRecognitionParam() {}

// MarshalJSON preserves the distinction between an inherited and an explicit zero threshold.
func (p OCRParam) MarshalJSON() ([]byte, error) {
	type NoMethod OCRParam
	var threshold *float64
	if p.EmitZeroThreshold || p.Threshold != 0 {
		threshold = &p.Threshold
	}
	return marshalJSON(struct {
		NoMethod
		Threshold *float64 `json:"threshold,omitempty"`
	}{NoMethod: NoMethod(p), Threshold: threshold})
}

// UnmarshalJSON maps the deprecated "text" alias to Expected when "expected"
// is absent and normalizes a single replace pair to a one-pair list,
// matching the native parser. A single pair must contain exactly two non-null
// strings. Omitted fields retain their existing values.
// On error the param is unchanged.
func (p *OCRParam) UnmarshalJSON(data []byte) error {
	decoded := struct {
		ROI         Target         `json:"roi,omitzero"`
		ROIOffset   Rect           `json:"roi_offset,omitzero"`
		Expected    StringList     `json:"expected,omitzero"`
		Engine      OCREngine      `json:"engine,omitempty"`
		Condition   *string        `json:"condition,omitempty"`
		Threshold   *float64       `json:"threshold,omitempty"`
		Replace     ocrReplaceList `json:"replace,omitempty"`
		OrderBy     OCROrderBy     `json:"order_by,omitempty"`
		Index       int            `json:"index,omitempty"`
		OnlyRec     bool           `json:"only_rec,omitempty"`
		Model       string         `json:"model,omitempty"`
		ColorFilter string         `json:"color_filter,omitempty"`
	}{
		ROI:         p.ROI,
		ROIOffset:   p.ROIOffset,
		Expected:    slices.Clone(p.Expected),
		Engine:      p.Engine,
		Replace:     slices.Clone(p.Replace),
		OrderBy:     p.OrderBy,
		Index:       p.Index,
		OnlyRec:     p.OnlyRec,
		Model:       p.Model,
		ColorFilter: p.ColorFilter,
	}
	if p.Condition != nil {
		value := *p.Condition
		decoded.Condition = &value
	}
	if err := unmarshalJSON(data, &decoded); err != nil {
		return err
	}
	expected := decoded.Expected
	text, present, err := ocrTextAliasJSON(data)
	if err != nil {
		return err
	}
	if present {
		expected = text
	}
	threshold, emitZero := p.Threshold, p.EmitZeroThreshold
	if decoded.Threshold != nil {
		threshold = *decoded.Threshold
		emitZero = threshold == 0
	}
	*p = OCRParam{
		ROI:               decoded.ROI,
		ROIOffset:         decoded.ROIOffset,
		Expected:          expected,
		Engine:            decoded.Engine,
		Condition:         decoded.Condition,
		Threshold:         threshold,
		EmitZeroThreshold: emitZero,
		Replace:           decoded.Replace,
		OrderBy:           decoded.OrderBy,
		Index:             decoded.Index,
		OnlyRec:           decoded.OnlyRec,
		Model:             decoded.Model,
		ColorFilter:       decoded.ColorFilter,
	}
	return nil
}

// ocrReplaceList decodes OCR replacement rules, accepting a single pair
// shorthand only when it contains exactly two non-null strings.
type ocrReplaceList [][2]string

// UnmarshalJSON validates and normalizes a single replacement pair.
// Nested arrays decode as [][2]string; null sets the slice to nil.
// On error the receiver is unchanged.
func (r *ocrReplaceList) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		inner := bytes.TrimSpace(trimmed[1:])
		if len(inner) > 0 && inner[0] != '[' && inner[0] != ']' {
			var pair []*string
			if err := unmarshalJSON(trimmed, &pair); err != nil {
				return fmt.Errorf("OCR replacement pair must contain exactly two strings: %w", err)
			}
			if len(pair) != 2 || pair[0] == nil || pair[1] == nil {
				return errors.New("OCR replacement pair must contain exactly two non-null strings")
			}
			*r = ocrReplaceList{{*pair[0], *pair[1]}}
			return nil
		}
	}
	var list orSingleList[[2]string]
	if err := list.UnmarshalJSON(data); err != nil {
		return err
	}
	*r = ocrReplaceList(list)
	return nil
}

// ocrTextAliasJSON decodes the deprecated "text" member only when "expected"
// is absent. The boolean reports an explicit text member, including null.
func ocrTextAliasJSON(data []byte) (StringList, bool, error) {
	var alias struct {
		Expected json.RawMessage `json:"expected,omitempty"`
		Text     json.RawMessage `json:"text,omitempty"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&alias); err != nil {
		return nil, false, err
	}
	if len(alias.Expected) != 0 || len(alias.Text) == 0 {
		return nil, false, nil
	}
	trimmed := bytes.TrimSpace(alias.Text)
	if bytes.Equal(trimmed, []byte("null")) {
		return nil, true, nil
	}
	var list StringList
	if err := unmarshalJSON(trimmed, &list); err != nil {
		return nil, false, err
	}
	return list, true, nil
}

// RecOCR creates an OCR recognition with the given parameters.
// All fields are optional; pass OCRParam{} for defaults.
func RecOCR(p OCRParam) *Recognition {
	param := p
	param.Expected = slices.Clone(p.Expected)
	param.Replace = slices.Clone(p.Replace)
	return &Recognition{
		Type:  RecognitionTypeOCR,
		Param: &param,
	}
}

// NeuralNetworkClassifyOrderBy defines the ordering options for neural network classification results.
type NeuralNetworkClassifyOrderBy OrderBy

// Neural network classification result ordering options the native parser
// accepts: Horizontal, Vertical, Score, Random, and Expected.
const (
	NeuralNetworkClassifyOrderByHorizontal = NeuralNetworkClassifyOrderBy(OrderByHorizontal)
	NeuralNetworkClassifyOrderByVertical   = NeuralNetworkClassifyOrderBy(OrderByVertical)
	NeuralNetworkClassifyOrderByScore      = NeuralNetworkClassifyOrderBy(OrderByScore)
	NeuralNetworkClassifyOrderByRandom     = NeuralNetworkClassifyOrderBy(OrderByRandom)
	NeuralNetworkClassifyOrderByExpected   = NeuralNetworkClassifyOrderBy(OrderByExpected)
)

// NeuralNetworkClassifyParam defines parameters for neural network classification.
type NeuralNetworkClassifyParam struct {
	// ROI specifies the region of interest for recognition.
	ROI Target `json:"roi,omitzero"`
	// ROIOffset specifies an offset applied to ROI. The zero value is omitted
	// to inherit the existing/default offset; an explicit zero offset cannot
	// be expressed with this value-type field.
	ROIOffset Rect `json:"roi_offset,omitzero"`
	// Labels specifies class names for label selection, debugging, and logging. Fills "Unknown" if not provided.
	// JSON input may be a single string or an array of strings.
	// Nil is omitted to inherit the existing/default labels; an empty
	// non-nil list clears them.
	Labels StringList `json:"labels,omitzero"`
	// Model specifies the model folder path relative to model/classify directory. Required. Only ONNX models supported.
	Model string `json:"model,omitempty"`
	// Expected selects class indices or labels, preserving their order.
	// Nil inherits the existing/default selection; an empty list matches all classes.
	Expected ClassSelectors `json:"expected,omitzero"`
	// OrderBy specifies how results are sorted. Default: Horizontal. Options: Horizontal | Vertical | Score | Random | Expected.
	OrderBy NeuralNetworkClassifyOrderBy `json:"order_by,omitempty"`
	// Index specifies which match to select from results.
	Index int `json:"index,omitempty"`
}

func (n NeuralNetworkClassifyParam) isRecognitionParam() {}

// RecNeuralNetworkClassify creates a NeuralNetworkClassify recognition with the given parameters.
// This classifies images at fixed positions into predefined categories.
func RecNeuralNetworkClassify(p NeuralNetworkClassifyParam) *Recognition {
	param := p
	param.Labels = slices.Clone(p.Labels)
	param.Expected = slices.Clone(p.Expected)
	return &Recognition{
		Type:  RecognitionTypeNeuralNetworkClassify,
		Param: &param,
	}
}

// NeuralNetworkDetectOrderBy defines the ordering options for neural network detection results.
type NeuralNetworkDetectOrderBy OrderBy

// Neural network detection result ordering options the native parser
// accepts: Horizontal, Vertical, Score, Area, Random, and Expected.
const (
	NeuralNetworkDetectOrderByHorizontal = NeuralNetworkDetectOrderBy(OrderByHorizontal)
	NeuralNetworkDetectOrderByVertical   = NeuralNetworkDetectOrderBy(OrderByVertical)
	NeuralNetworkDetectOrderByScore      = NeuralNetworkDetectOrderBy(OrderByScore)
	NeuralNetworkDetectOrderByArea       = NeuralNetworkDetectOrderBy(OrderByArea)
	NeuralNetworkDetectOrderByRandom     = NeuralNetworkDetectOrderBy(OrderByRandom)
	NeuralNetworkDetectOrderByExpected   = NeuralNetworkDetectOrderBy(OrderByExpected)
)

// NeuralNetworkDetectParam defines parameters for neural network object detection.
type NeuralNetworkDetectParam struct {
	// ROI specifies the region of interest for recognition.
	ROI Target `json:"roi,omitzero"`
	// ROIOffset specifies an offset applied to ROI. The zero value is omitted
	// to inherit the existing/default offset; an explicit zero offset cannot
	// be expressed with this value-type field.
	ROIOffset Rect `json:"roi_offset,omitzero"`
	// Labels specifies class names for label selection, debugging, and logging. Auto-reads from model metadata if not provided.
	// JSON input may be a single string or an array of strings.
	// Nil is omitted to inherit the existing/default labels; an empty
	// non-nil list clears them.
	Labels StringList `json:"labels,omitzero"`
	// Model specifies the model folder path relative to model/detect directory. Required. Supports YOLOv8/YOLOv11 ONNX models.
	Model string `json:"model,omitempty"`
	// Expected selects class indices or labels, preserving their order.
	// Nil inherits the existing/default selection; an empty list matches all
	// classes, subject to Threshold.
	Expected ClassSelectors `json:"expected,omitzero"`
	// Threshold specifies confidence thresholds in [0, 1], in Expected order.
	// Nil or an empty list inherits the existing thresholds or defaults to 0.3.
	// A single threshold applies to all expected classes; otherwise lengths must match.
	// A nonempty list containing 0 sends zero explicitly.
	// JSON input may be a number or an array; encoding always uses an array.
	Threshold []float64 `json:"threshold,omitempty"`
	// OrderBy specifies how results are sorted. Default: Horizontal. Options: Horizontal | Vertical | Score | Area | Random | Expected
	OrderBy NeuralNetworkDetectOrderBy `json:"order_by,omitempty"`
	// Index specifies which match to select from results.
	Index int `json:"index,omitempty"`
}

func (n NeuralNetworkDetectParam) isRecognitionParam() {}

// UnmarshalJSON normalizes a scalar threshold to a one-element list.
// Invalid parameter values leave the receiver unchanged.
func (p *NeuralNetworkDetectParam) UnmarshalJSON(data []byte) error {
	raw := struct {
		ROI       Target                        `json:"roi,omitzero"`
		ROIOffset Rect                          `json:"roi_offset,omitzero"`
		Labels    StringList                    `json:"labels,omitzero"`
		Model     string                        `json:"model,omitempty"`
		Expected  ClassSelectors                `json:"expected,omitzero"`
		Threshold neuralNetworkDetectThresholds `json:"threshold,omitempty"`
		OrderBy   NeuralNetworkDetectOrderBy    `json:"order_by,omitempty"`
		Index     int                           `json:"index,omitempty"`
	}{
		ROI:       p.ROI,
		ROIOffset: p.ROIOffset,
		Labels:    slices.Clone(p.Labels),
		Model:     p.Model,
		Expected:  slices.Clone(p.Expected),
		Threshold: neuralNetworkDetectThresholds(slices.Clone(p.Threshold)),
		OrderBy:   p.OrderBy,
		Index:     p.Index,
	}
	if err := unmarshalJSON(data, &raw); err != nil {
		return err
	}
	*p = NeuralNetworkDetectParam{
		ROI:       raw.ROI,
		ROIOffset: raw.ROIOffset,
		Labels:    raw.Labels,
		Model:     raw.Model,
		Expected:  raw.Expected,
		Threshold: []float64(raw.Threshold),
		OrderBy:   raw.OrderBy,
		Index:     raw.Index,
	}
	return nil
}

type neuralNetworkDetectThresholds []float64

// UnmarshalJSON accepts a JSON number or an array of numbers and normalizes
// a scalar to a one-element list. Invalid input, including null items,
// leaves the receiver unchanged.
func (t *neuralNetworkDetectThresholds) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	var values []*float64
	if len(data) > 0 && data[0] == '[' {
		if err := unmarshalJSON(data, &values); err != nil {
			return err
		}
	} else {
		var value *float64
		if err := unmarshalJSON(data, &value); err != nil {
			return err
		}
		values = []*float64{value}
	}
	thresholds := make(neuralNetworkDetectThresholds, len(values))
	for i, value := range values {
		if value == nil {
			return errors.New("neural network detection threshold must contain only numbers")
		}
		thresholds[i] = *value
	}
	*t = thresholds
	return nil
}

// RecNeuralNetworkDetect creates a NeuralNetworkDetect recognition with the given parameters.
// This detects objects at arbitrary positions using deep learning models like YOLO.
func RecNeuralNetworkDetect(p NeuralNetworkDetectParam) *Recognition {
	param := p
	param.Labels = slices.Clone(p.Labels)
	param.Expected = slices.Clone(p.Expected)
	param.Threshold = slices.Clone(p.Threshold)
	return &Recognition{
		Type:  RecognitionTypeNeuralNetworkDetect,
		Param: &param,
	}
}

// SubRecognitionItem is one element of And all_of / Or any_of.
// It is either a node name (string reference) or a v2 inline recognition with a recognition object and optional sub_name.
// GetNodeData from C++ outputs: all_of/any_of as array of string | object; this type supports both.
type SubRecognitionItem struct {
	// NodeName is set when the JSON value is a string (reference to another node by name).
	NodeName string
	// Inline is set when the JSON value is an object (inline recognition with type, param, sub_name).
	// The v2 JSON envelope nests type and param under recognition.
	Inline *InlineSubRecognition
}

// UnmarshalJSON supports both string (node name) and object (inline recognition).
func (s *SubRecognitionItem) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil
	}
	if trimmed[0] == '"' {
		var nodeName string
		if err := unmarshalJSON(data, &nodeName); err != nil {
			return err
		}
		s.NodeName = nodeName
		s.Inline = nil
		return nil
	}
	if trimmed[0] == '{' {
		inline := &InlineSubRecognition{}
		if err := unmarshalJSON(data, inline); err != nil {
			return err
		}
		s.NodeName = ""
		s.Inline = inline
		return nil
	}
	return errors.New("SubRecognitionItem: expected string or object")
}

// MarshalJSON outputs a string when NodeName is set, the inline object when
// Inline is set, and null when both are zero values.
func (s SubRecognitionItem) MarshalJSON() ([]byte, error) {
	if s.NodeName != "" {
		return marshalJSON(s.NodeName)
	}
	if s.Inline != nil {
		return marshalJSON(s.Inline)
	}
	return []byte("null"), nil
}

// Ref returns a SubRecognitionItem that references another node by name.
func Ref(nodeName string) SubRecognitionItem {
	return SubRecognitionItem{NodeName: nodeName}
}

// Inline builds a SubRecognitionItem from a recognition; optional name is the sub_name.
// Example: RecOr(Inline(RecTemplateMatch(...)), Inline(RecColorMatch(...)))
// Example: RecAnd(Ref("A"), Inline(RecDirectHit(), "sub1")).SetBoxIndex(1)
func Inline(rec *Recognition, name ...string) SubRecognitionItem {
	subName := ""
	if len(name) > 0 {
		subName = name[0]
	}
	return SubRecognitionItem{Inline: newInlineSub(subName, rec)}
}

// InlineSubRecognition is a v2 inline sub-recognition in all_of/any_of.
// Input accepts the protocol envelope {"sub_name": "...", "recognition": {type, param}},
// the v1 form with "recognition" holding a bare type name (parameters flat
// on the sub item), and the flat native dump {"sub_name", "type", "param"};
// all of them normalize into this v2 model, and encoding always emits the
// envelope.
// SubName is retained by both And and Or; only And uses it to resolve later sub-recognition ROIs.
type InlineSubRecognition struct {
	// SubName names the inline sub-recognition. Only And uses it, to resolve
	// the ROIs of later sub-recognitions.
	SubName string `json:"sub_name,omitempty"`
	Recognition
}

// MarshalJSON encodes the v2 recognition envelope used by MaaFramework.
func (n InlineSubRecognition) MarshalJSON() ([]byte, error) {
	return marshalJSON(struct {
		SubName     string      `json:"sub_name,omitempty"`
		Recognition Recognition `json:"recognition"`
	}{SubName: n.SubName, Recognition: n.Recognition})
}

// UnmarshalJSON decodes the protocol envelope, the v1 form where
// "recognition" holds a bare type name (parameters flat on the sub item, as
// the native parser reads them), and the flat native dump form when the
// recognition key is absent. On error the receiver is unchanged.
func (n *InlineSubRecognition) UnmarshalJSON(data []byte) error {
	type Alias struct {
		SubName     string          `json:"sub_name,omitempty"`
		Recognition json.RawMessage `json:"recognition,omitempty"`
	}
	var alias Alias
	if err := unmarshalJSON(data, &alias); err != nil {
		return err
	}

	decoded := *n
	decoded.SubName = alias.SubName
	switch {
	case len(alias.Recognition) == 0:
		if err := unmarshalJSON(data, &decoded.Recognition); err != nil {
			return err
		}
	case bytes.TrimSpace(alias.Recognition)[0] == '"':
		if err := unmarshalJSON(alias.Recognition, &decoded.Recognition.Type); err != nil {
			return err
		}
		// v1 form: the native parser reads parameters from the whole sub item.
		param, err := decodeRecognitionParam(decoded.Recognition.Type, data)
		if err != nil {
			return err
		}
		decoded.Recognition.Param = param
	default:
		if err := unmarshalJSON(alias.Recognition, &decoded.Recognition); err != nil {
			return err
		}
	}
	*n = decoded
	return nil
}

func newInlineSub(subName string, recognition *Recognition) *InlineSubRecognition {
	return &InlineSubRecognition{
		SubName:     subName,
		Recognition: *recognition,
	}
}

// AndRecognitionParam defines parameters for AND recognition.
// AllOf elements are either node name strings or inline recognitions.
type AndRecognitionParam struct {
	// AllOf lists the sub-recognitions that must all succeed. Elements are
	// node name references or inline recognitions (SubRecognitionItem).
	AllOf []SubRecognitionItem `json:"all_of,omitempty"`
	// BoxIndex selects which all_of result's box to use as the final box.
	// The native parser requires 0 <= box_index < len(all_of); the default 0
	// uses the first result.
	BoxIndex int `json:"box_index,omitempty"`
}

func (n AndRecognitionParam) isRecognitionParam() {}

// RecAnd creates an AND recognition that requires all sub-recognitions to succeed.
// Use SetBoxIndex to set which result's box to use.
// Example: RecAnd(Ref("NodeA"), Inline(RecDirectHit(), "sub1")).SetBoxIndex(1)
func RecAnd(items ...SubRecognitionItem) *Recognition {
	param := &AndRecognitionParam{AllOf: slices.Clone(items)}
	return &Recognition{Type: RecognitionTypeAnd, Param: param}
}

// OrRecognitionParam defines parameters for OR recognition.
// AnyOf elements are either node name strings or inline recognitions.
type OrRecognitionParam struct {
	// AnyOf lists the sub-recognitions, one of which must succeed. Elements
	// are node name references or inline recognitions (SubRecognitionItem).
	AnyOf []SubRecognitionItem `json:"any_of,omitempty"`
}

func (n OrRecognitionParam) isRecognitionParam() {}

// RecOr creates an OR recognition that succeeds if any sub-recognition succeeds.
func RecOr(anyOf ...SubRecognitionItem) *Recognition {
	param := &OrRecognitionParam{
		AnyOf: slices.Clone(anyOf),
	}
	return &Recognition{
		Type:  RecognitionTypeOr,
		Param: param,
	}
}

// CustomRecognitionParam defines parameters for custom recognition handlers.
type CustomRecognitionParam struct {
	// ROI specifies the region of interest for recognition.
	ROI Target `json:"roi,omitzero"`
	// ROIOffset specifies an offset applied to ROI. The zero value is omitted
	// to inherit the existing/default offset; an explicit zero offset cannot
	// be expressed with this value-type field.
	ROIOffset Rect `json:"roi_offset,omitzero"`
	// CustomRecognition specifies the recognizer name registered via MaaResourceRegisterCustomRecognition. Required.
	CustomRecognition string `json:"custom_recognition,omitempty"`
	// CustomRecognitionParam specifies custom parameters passed to the recognition callback.
	CustomRecognitionParam any `json:"custom_recognition_param,omitempty"`
	// Index selects a result from the callback's filtered results, in callback order.
	// Negative indices count from the end; out-of-range indices produce no match.
	// Zero is omitted to inherit the existing/default index (normally zero), so
	// this field cannot reset an inherited nonzero index to zero.
	Index int `json:"index,omitempty"`
}

func (n CustomRecognitionParam) isRecognitionParam() {}

// RecCustom creates a Custom recognition with the given parameters.
func RecCustom(p CustomRecognitionParam) *Recognition {
	param := p
	return &Recognition{
		Type:  RecognitionTypeCustom,
		Param: &param,
	}
}
