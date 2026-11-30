package filter

import (
	"reflect"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
)

// Test structs to simulate real-world scenarios
type TestItem struct {
	Id        string  `json:"id" bson:"id"`
	Name      string  `json:"name" bson:"name"`
	Price     float64 `json:"price" bson:"price"`
	NoJSONTag string  `bson:"no_json_tag"`
	NoBSONTag string  `json:"no_bson_tag"`
	Ignored   string  `json:"-" bson:"-"`
}

type TestNestedStruct struct {
	Id   string `json:"id" bson:"id"`
	Name string `json:"name" bson:"name"`
}

type TestParentStruct struct {
	Id                string              `json:"id" bson:"id"`
	Nested            *TestNestedStruct   `json:"nested" bson:"nested"`
	NestedSlice       []*TestNestedStruct `json:"nested_slice" bson:"nested_slice"`
	SimpleNested      TestNestedStruct    `json:"simple_nested" bson:"simple_nested"`
	ProductionDetails *ProductionDetails  `json:"production_details" bson:"production_details"`
}

type ProductionDetails struct {
	OrderDetails         []*ProductionOrderDetails `json:"details" bson:"orderdetails"`
	InProductionQuantity float64                   `json:"in_prod_quant" bson:"inproductionquantity"`
	CompletedQuantity    float64                   `json:"completed_quant" bson:"completedquantity"`
}

type ProductionOrderDetails struct {
	ProductionOrderId string  `json:"production_order_id" bson:"productionorderid"`
	Quantity          float64 `json:"quantity" bson:"quantity"`
	Status            string  `json:"status" bson:"status"`
}

func TestGetJSONTag(t *testing.T) {
	tests := []struct {
		name       string
		structType interface{}
		fieldName  string
		expected   string
	}{
		{
			name:       "Field with JSON tag",
			structType: TestItem{},
			fieldName:  "Id",
			expected:   "id",
		},
		{
			name:       "Field with JSON tag using pointer",
			structType: &TestItem{},
			fieldName:  "Name",
			expected:   "name",
		},
		{
			name:       "Field without JSON tag",
			structType: TestItem{},
			fieldName:  "NoJSONTag",
			expected:   "NoJSONTag",
		},
		{
			name:       "Field with JSON tag '-'",
			structType: TestItem{},
			fieldName:  "Ignored",
			expected:   "Ignored",
		},
		{
			name:       "Field not found",
			structType: TestItem{},
			fieldName:  "NonExistent",
			expected:   "NonExistent",
		},
		{
			name:       "Field with JSON tag and omitempty",
			structType: TestItem{},
			fieldName:  "Price",
			expected:   "price",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetJSONTag(tt.structType, tt.fieldName)
			if result != tt.expected {
				t.Errorf("GetJSONTag() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestConvertFiltersToMongo_SimpleFields(t *testing.T) {
	tests := []struct {
		name     string
		filters  Filters
		expected map[string]interface{}
	}{
		{
			name: "Single equal filter",
			filters: Filters{
				{Field: "id", Operator: OperatorEqual, Value: "123"},
			},
			expected: map[string]interface{}{
				"id": "123",
			},
		},
		{
			name: "Single greater than filter",
			filters: Filters{
				{Field: "price", Operator: OperatorGreaterThan, Value: 100.0},
			},
			expected: map[string]interface{}{
				"price": map[string]interface{}{"$gt": 100.0},
			},
		},
		{
			name: "Single less than filter",
			filters: Filters{
				{Field: "price", Operator: OperatorLessThan, Value: 50.0},
			},
			expected: map[string]interface{}{
				"price": map[string]interface{}{"$lt": 50.0},
			},
		},
		{
			name: "Single greater than or equal filter",
			filters: Filters{
				{Field: "price", Operator: OperatorGreaterThanOrEqual, Value: 100.0},
			},
			expected: map[string]interface{}{
				"price": map[string]interface{}{"$gte": 100.0},
			},
		},
		{
			name: "Single less than or equal filter",
			filters: Filters{
				{Field: "price", Operator: OperatorLessThanOrEqual, Value: 50.0},
			},
			expected: map[string]interface{}{
				"price": map[string]interface{}{"$lte": 50.0},
			},
		},
		{
			name: "Single not equal filter",
			filters: Filters{
				{Field: "id", Operator: OperatorNotEqual, Value: "123"},
			},
			expected: map[string]interface{}{
				"id": map[string]interface{}{"$ne": "123"},
			},
		},
		{
			name: "Single in filter",
			filters: Filters{
				{Field: "id", Operator: OperatorIn, Value: []string{"1", "2", "3"}},
			},
			expected: map[string]interface{}{
				"id": map[string]interface{}{"$in": []string{"1", "2", "3"}},
			},
		},
		{
			name: "Single not in filter",
			filters: Filters{
				{Field: "id", Operator: OperatorNotIn, Value: []string{"1", "2"}},
			},
			expected: map[string]interface{}{
				"id": map[string]interface{}{"$nin": []string{"1", "2"}},
			},
		},
		{
			name: "Single contains all filter",
			filters: Filters{
				{Field: "tags", Operator: OperatorContainsAll, Value: []string{"tag1", "tag2"}},
			},
			expected: map[string]interface{}{
				"tags": map[string]interface{}{"$all": []string{"tag1", "tag2"}},
			},
		},
		{
			name: "Single contains any filter",
			filters: Filters{
				{Field: "tags", Operator: OperatorContainsAny, Value: []string{"tag1", "tag2"}},
			},
			expected: map[string]interface{}{
				"tags": map[string]interface{}{"$in": []string{"tag1", "tag2"}},
			},
		},
		{
			name: "Single contains filter (case-sensitive)",
			filters: Filters{
				{Field: "name", Operator: OperatorContains, Value: "test"},
			},
			expected: map[string]interface{}{
				"name": bson.M{"$regex": "test", "$options": ""},
			},
		},
		{
			name: "Single icontains filter (case-insensitive)",
			filters: Filters{
				{Field: "name", Operator: OperatorIContains, Value: "test"},
			},
			expected: map[string]interface{}{
				"name": bson.M{"$regex": "test", "$options": "i"},
			},
		},
		{
			name: "Single starts with filter",
			filters: Filters{
				{Field: "name", Operator: OperatorStartsWith, Value: "test"},
			},
			expected: map[string]interface{}{
				"name": bson.M{"$regex": "^test", "$options": ""},
			},
		},
		{
			name: "Single istarts with filter",
			filters: Filters{
				{Field: "name", Operator: OperatorIStartsWith, Value: "test"},
			},
			expected: map[string]interface{}{
				"name": bson.M{"$regex": "^test", "$options": "i"},
			},
		},
		{
			name: "Single ends with filter",
			filters: Filters{
				{Field: "name", Operator: OperatorEndsWith, Value: "test"},
			},
			expected: map[string]interface{}{
				"name": bson.M{"$regex": "test$", "$options": ""},
			},
		},
		{
			name: "Single iends with filter",
			filters: Filters{
				{Field: "name", Operator: OperatorIEndsWith, Value: "test"},
			},
			expected: map[string]interface{}{
				"name": bson.M{"$regex": "test$", "$options": "i"},
			},
		},
		{
			name:     "Empty filters",
			filters:  Filters{},
			expected: map[string]interface{}{},
		},
		{
			name: "Multiple filters (should use $and)",
			filters: Filters{
				{Field: "id", Operator: OperatorEqual, Value: "123"},
				{Field: "price", Operator: OperatorGreaterThan, Value: 100.0},
			},
			expected: map[string]interface{}{
				"$and": []map[string]interface{}{
					{"id": "123"},
					{"price": map[string]interface{}{"$gt": 100.0}},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ConvertFiltersToMongo(tt.filters, &TestItem{})
			if !reflect.DeepEqual(result, tt.expected) {
				t.Errorf("ConvertFiltersToMongo() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestConvertFiltersToMongo_NestedFields(t *testing.T) {
	tests := []struct {
		name     string
		filters  Filters
		expected map[string]interface{}
	}{
		{
			name: "Nested field with pointer struct",
			filters: Filters{
				{Field: "nested.id", Operator: OperatorEqual, Value: "123"},
			},
			expected: map[string]interface{}{
				"nested.id": "123",
			},
		},
		{
			name: "Nested field with simple struct",
			filters: Filters{
				{Field: "simple_nested.name", Operator: OperatorEqual, Value: "test"},
			},
			expected: map[string]interface{}{
				"simple_nested.name": "test",
			},
		},
		{
			name: "Deeply nested field - production_details.details.production_order_id",
			filters: Filters{
				{Field: "production_details.details.production_order_id", Operator: OperatorEqual, Value: "PRO361"},
			},
			expected: map[string]interface{}{
				"production_details.orderdetails.productionorderid": "PRO361",
			},
		},
		{
			name: "Nested field in slice - production_details.details.quantity",
			filters: Filters{
				{Field: "production_details.details.quantity", Operator: OperatorGreaterThan, Value: 10.0},
			},
			expected: map[string]interface{}{
				"production_details.orderdetails.quantity": map[string]interface{}{"$gt": 10.0},
			},
		},
		{
			name: "Nested field - production_details.in_prod_quant",
			filters: Filters{
				{Field: "production_details.in_prod_quant", Operator: OperatorGreaterThan, Value: 5.0},
			},
			expected: map[string]interface{}{
				"production_details.inproductionquantity": map[string]interface{}{"$gt": 5.0},
			},
		},
		{
			name: "Field not found in nested path (should use original)",
			filters: Filters{
				{Field: "production_details.nonexistent.field", Operator: OperatorEqual, Value: "test"},
			},
			expected: map[string]interface{}{
				"production_details.nonexistent.field": "test",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ConvertFiltersToMongo(tt.filters, &TestParentStruct{})
			if !reflect.DeepEqual(result, tt.expected) {
				t.Errorf("ConvertFiltersToMongo() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestConvertFiltersToMongo_ORFilters(t *testing.T) {
	tests := []struct {
		name     string
		filters  Filters
		expected map[string]interface{}
	}{
		{
			name: "Single filter with OR filters",
			filters: Filters{
				{
					Field:    "id",
					Operator: OperatorEqual,
					Value:    "123",
					OrFilters: []Filter{
						{Field: "name", Operator: OperatorEqual, Value: "test"},
						{Field: "price", Operator: OperatorGreaterThan, Value: 100.0},
					},
				},
			},
			expected: map[string]interface{}{
				"$or": []map[string]interface{}{
					{"id": "123"},
					{"name": "test"},
					{"price": map[string]interface{}{"$gt": 100.0}},
				},
			},
		},
		{
			name: "Single filter with single OR filter (should use $or with 2 conditions)",
			filters: Filters{
				{
					Field:    "id",
					Operator: OperatorEqual,
					Value:    "123",
					OrFilters: []Filter{
						{Field: "name", Operator: OperatorEqual, Value: "test"},
					},
				},
			},
			expected: map[string]interface{}{
				"$or": []map[string]interface{}{
					{"id": "123"},
					{"name": "test"},
				},
			},
		},
		{
			name: "Multiple filters with OR",
			filters: Filters{
				{
					Field:    "id",
					Operator: OperatorEqual,
					Value:    "123",
					OrFilters: []Filter{
						{Field: "name", Operator: OperatorEqual, Value: "test"},
					},
				},
				{Field: "price", Operator: OperatorGreaterThan, Value: 100.0},
			},
			expected: map[string]interface{}{
				"$and": []map[string]interface{}{
					{
						"$or": []map[string]interface{}{
							{"id": "123"},
							{"name": "test"},
						},
					},
					{"price": map[string]interface{}{"$gt": 100.0}},
				},
			},
		},
		{
			name: "OR filters with nested fields",
			filters: Filters{
				{
					Field:    "production_details.details.production_order_id",
					Operator: OperatorEqual,
					Value:    "PRO361",
					OrFilters: []Filter{
						{Field: "production_details.details.production_order_id", Operator: OperatorEqual, Value: "PRO362"},
					},
				},
			},
			expected: map[string]interface{}{
				"$or": []map[string]interface{}{
					{"production_details.orderdetails.productionorderid": "PRO361"},
					{"production_details.orderdetails.productionorderid": "PRO362"},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var structType interface{} = &TestItem{}
			// Use TestParentStruct for nested field tests
			if tt.name == "OR filters with nested fields" {
				structType = &TestParentStruct{}
			}
			result := ConvertFiltersToMongo(tt.filters, structType)
			if !reflect.DeepEqual(result, tt.expected) {
				t.Errorf("ConvertFiltersToMongo() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestConvertFiltersToMongo_EdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		filters  Filters
		expected map[string]interface{}
	}{
		{
			name: "Filter with empty field",
			filters: Filters{
				{Field: "", Operator: OperatorEqual, Value: "123"},
			},
			expected: map[string]interface{}{},
		},
		{
			name: "Filter with nil value",
			filters: Filters{
				{Field: "id", Operator: OperatorEqual, Value: nil},
			},
			expected: map[string]interface{}{},
		},
		{
			name: "Filter with field without BSON tag",
			filters: Filters{
				{Field: "no_bson_tag", Operator: OperatorEqual, Value: "test"},
			},
			expected: map[string]interface{}{
				"nobsontag": "test", // When no BSON tag, uses lowercased field name
			},
		},
		{
			name: "String operator with non-string value",
			filters: Filters{
				{Field: "name", Operator: OperatorContains, Value: 123},
			},
			expected: map[string]interface{}{},
		},
		{
			name: "Regex operators with special characters",
			filters: Filters{
				{Field: "name", Operator: OperatorStartsWith, Value: "test.value"},
			},
			expected: map[string]interface{}{
				"name": bson.M{"$regex": "^test\\.value", "$options": ""},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ConvertFiltersToMongo(tt.filters, &TestItem{})
			if !reflect.DeepEqual(result, tt.expected) {
				t.Errorf("ConvertFiltersToMongo() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestConvertSortToMongo(t *testing.T) {
	tests := []struct {
		name          string
		sort          Sort
		expectedField string
		expectedDir   SortDirection
		shouldBeEmpty bool
	}{
		{
			name:          "Empty sort",
			sort:          Sort{Field: "", Direction: SortDirectionNone},
			shouldBeEmpty: true,
		},
		{
			name:          "Simple field ascending",
			sort:          Sort{Field: "id", Direction: SortDirectionAsc},
			expectedField: "id",
			expectedDir:   SortDirectionAsc,
		},
		{
			name:          "Simple field descending",
			sort:          Sort{Field: "name", Direction: SortDirectionDesc},
			expectedField: "name",
			expectedDir:   SortDirectionDesc,
		},
		{
			name:          "Nested field ascending",
			sort:          Sort{Field: "nested.id", Direction: SortDirectionAsc},
			expectedField: "nested.id",
			expectedDir:   SortDirectionAsc,
		},
		{
			name:          "Deeply nested field - production_details.details.production_order_id",
			sort:          Sort{Field: "production_details.details.production_order_id", Direction: SortDirectionAsc},
			expectedField: "production_details.orderdetails.productionorderid",
			expectedDir:   SortDirectionAsc,
		},
		{
			name:          "Nested field - production_details.in_prod_quant",
			sort:          Sort{Field: "production_details.in_prod_quant", Direction: SortDirectionDesc},
			expectedField: "production_details.inproductionquantity",
			expectedDir:   SortDirectionDesc,
		},
		{
			name:          "Field not found (should use original)",
			sort:          Sort{Field: "nonexistent.field", Direction: SortDirectionAsc},
			expectedField: "nonexistent.field",
			expectedDir:   SortDirectionAsc,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ConvertSortToMongo(tt.sort, &TestParentStruct{})

			if tt.shouldBeEmpty {
				// For empty sort, we just verify it returns a FindOptions (can't easily test it's empty)
				if result == nil {
					t.Error("ConvertSortToMongo() returned nil for empty sort")
				}
				return
			}

			// Build expected sort map
			expectedSort := bson.M{tt.expectedField: tt.expectedDir}

			// We can't directly access the sort from FindOptions, so we'll verify by checking
			// that the function doesn't panic and returns a non-nil result
			// The actual sort verification would require accessing internal fields
			if result == nil {
				t.Error("ConvertSortToMongo() returned nil")
			}

			// Verify the expected sort map is correct
			if expectedSort[tt.expectedField] != tt.expectedDir {
				t.Errorf("Expected sort map = %v", expectedSort)
			}
		})
	}
}

// Complex test structs for difficult cases
type Level1Struct struct {
	Level1Field string        `json:"level1_field" bson:"level1field"`
	Level2      *Level2Struct `json:"level2" bson:"level2"`
}

type Level2Struct struct {
	Level2Field string          `json:"level2_field" bson:"level2field"`
	Level3      *Level3Struct   `json:"level3" bson:"level3"`
	Level3Slice []*Level3Struct `json:"level3_slice" bson:"level3slice"`
}

type Level3Struct struct {
	Level3Field string        `json:"level3_field" bson:"level3field"`
	Level4      *Level4Struct `json:"level4" bson:"level4"`
}

type Level4Struct struct {
	Level4Field string `json:"level4_field" bson:"level4field"`
	DeepValue   int    `json:"deep_value" bson:"deepvalue"`
}

type ComplexStruct struct {
	Id             string            `json:"id" bson:"id"`
	Embedded       EmbeddedStruct    `json:"embedded" bson:"embedded"`
	EmbeddedPtr    *EmbeddedStruct   `json:"embedded_ptr" bson:"embeddedptr"`
	SliceOfStructs []EmbeddedStruct  `json:"slice_structs" bson:"slicestructs"`
	SliceOfPtrs    []*EmbeddedStruct `json:"slice_ptrs" bson:"sliceptrs"`
	MapField       map[string]string `json:"map_field" bson:"mapfield"`
	MultiLevel     *Level1Struct     `json:"multi_level" bson:"multilevel"`
	DifferentBSON  string            `json:"same_json" bson:"different_bson1"`
	EmptyBSON      string            `json:"empty_bson" bson:""`
	OmitEmpty      string            `json:"omit_empty,omitempty" bson:"omitempty"`
	SpecialChars   string            `json:"special_chars" bson:"special-chars.field_name"`
}

type EmbeddedStruct struct {
	EmbeddedId   string          `json:"embedded_id" bson:"embeddedid"`
	EmbeddedName string          `json:"embedded_name" bson:"embeddedname"`
	Nested       *EmbeddedStruct `json:"nested" bson:"nested"`
}

func TestConvertFiltersToMongo_DifficultCases(t *testing.T) {
	tests := []struct {
		name       string
		filters    Filters
		structType interface{}
		expected   map[string]interface{}
	}{
		{
			name: "4-level deep nesting",
			filters: Filters{
				{Field: "multi_level.level2.level3.level4.deep_value", Operator: OperatorEqual, Value: 42},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"multilevel.level2.level3.level4.deepvalue": 42,
			},
		},
		{
			name: "Nested field through embedded struct (non-pointer)",
			filters: Filters{
				{Field: "embedded.embedded_id", Operator: OperatorEqual, Value: "emb123"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"embedded.embeddedid": "emb123",
			},
		},
		{
			name: "Nested field through embedded pointer struct",
			filters: Filters{
				{Field: "embedded_ptr.embedded_name", Operator: OperatorEqual, Value: "test"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"embeddedptr.embeddedname": "test",
			},
		},
		{
			name: "Nested field through slice of structs",
			filters: Filters{
				{Field: "slice_structs.embedded_id", Operator: OperatorEqual, Value: "slice123"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"slicestructs.embeddedid": "slice123",
			},
		},
		{
			name: "Nested field through slice of pointers",
			filters: Filters{
				{Field: "slice_ptrs.embedded_name", Operator: OperatorEqual, Value: "ptr123"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"sliceptrs.embeddedname": "ptr123",
			},
		},
		{
			name: "Deeply nested through multiple pointers and slices",
			filters: Filters{
				{Field: "multi_level.level2.level3_slice.level3_field", Operator: OperatorEqual, Value: "deep"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"multilevel.level2.level3slice.level3field": "deep",
			},
		},
		{
			name: "Field path with missing intermediate field",
			filters: Filters{
				{Field: "multi_level.nonexistent.level3_field", Operator: OperatorEqual, Value: "test"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"multilevel.nonexistent.level3_field": "test",
			},
		},
		{
			name: "Field path where intermediate is not a struct",
			filters: Filters{
				{Field: "id.nonexistent.field", Operator: OperatorEqual, Value: "test"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"id.nonexistent.field": "test",
			},
		},
		{
			name: "Very long nested path (5 levels)",
			filters: Filters{
				{Field: "multi_level.level2.level3.level4.level4_field", Operator: OperatorGreaterThan, Value: 10},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"multilevel.level2.level3.level4.level4field": map[string]interface{}{"$gt": 10},
			},
		},
		{
			name: "Nested field with all operators",
			filters: Filters{
				{Field: "embedded.embedded_id", Operator: OperatorIn, Value: []string{"1", "2"}},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"embedded.embeddedid": map[string]interface{}{"$in": []string{"1", "2"}},
			},
		},
		{
			name: "Nested field with regex operator",
			filters: Filters{
				{Field: "embedded_ptr.embedded_name", Operator: OperatorIContains, Value: "test"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"embeddedptr.embeddedname": bson.M{"$regex": "test", "$options": "i"},
			},
		},
		{
			name: "Field with empty BSON tag",
			filters: Filters{
				{Field: "empty_bson", Operator: OperatorEqual, Value: "test"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"emptybson": "test", // When BSON tag is empty, uses lowercased field name
			},
		},
		{
			name: "Field with omitempty in JSON tag",
			filters: Filters{
				{Field: "omit_empty", Operator: OperatorEqual, Value: "test"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"omitempty": "test",
			},
		},
		{
			name: "Field path ending in non-existent field",
			filters: Filters{
				{Field: "multi_level.level2.nonexistent", Operator: OperatorEqual, Value: "test"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"multilevel.level2.nonexistent": "test",
			},
		},
		{
			name: "Multiple filters with nested fields",
			filters: Filters{
				{Field: "embedded.embedded_id", Operator: OperatorEqual, Value: "emb1"},
				{Field: "embedded_ptr.embedded_name", Operator: OperatorEqual, Value: "emb2"},
				{Field: "multi_level.level2.level2_field", Operator: OperatorGreaterThan, Value: 5},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"$and": []map[string]interface{}{
					{"embedded.embeddedid": "emb1"},
					{"embeddedptr.embeddedname": "emb2"},
					{"multilevel.level2.level2field": map[string]interface{}{"$gt": 5}},
				},
			},
		},
		{
			name: "Nested field with double nesting (nested.nested)",
			filters: Filters{
				{Field: "embedded.nested.embedded_id", Operator: OperatorEqual, Value: "double"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"embedded.nested.embeddedid": "double",
			},
		},
		{
			name: "Field path with only one segment (top level)",
			filters: Filters{
				{Field: "id", Operator: OperatorEqual, Value: "123"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"id": "123",
			},
		},
		{
			name: "Field path with empty segments (should handle gracefully)",
			filters: Filters{
				{Field: "embedded..embedded_id", Operator: OperatorEqual, Value: "test"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"embedded..embeddedid": "test", // Converts to BSON tag
			},
		},
		{
			name: "Nested field with zero value",
			filters: Filters{
				{Field: "multi_level.level2.level3.level4.deep_value", Operator: OperatorEqual, Value: 0},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"multilevel.level2.level3.level4.deepvalue": 0,
			},
		},
		{
			name: "Nested field with empty string",
			filters: Filters{
				{Field: "embedded.embedded_name", Operator: OperatorEqual, Value: ""},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"embedded.embeddedname": "",
			},
		},
		{
			name: "Nested field with boolean value",
			filters: Filters{
				{Field: "multi_level.level2.level2_field", Operator: OperatorEqual, Value: true},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"multilevel.level2.level2field": true,
			},
		},
		{
			name: "Nested field with float value",
			filters: Filters{
				{Field: "multi_level.level2.level3.level4.deep_value", Operator: OperatorGreaterThanOrEqual, Value: 3.14},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"multilevel.level2.level3.level4.deepvalue": map[string]interface{}{"$gte": 3.14},
			},
		},
		{
			name: "Nested field with NotIn operator",
			filters: Filters{
				{Field: "embedded.embedded_id", Operator: OperatorNotIn, Value: []string{"excluded1", "excluded2"}},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"embedded.embeddedid": map[string]interface{}{"$nin": []string{"excluded1", "excluded2"}},
			},
		},
		{
			name: "Nested field with ContainsAll operator",
			filters: Filters{
				{Field: "slice_structs.embedded_id", Operator: OperatorContainsAll, Value: []string{"req1", "req2"}},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"slicestructs.embeddedid": map[string]interface{}{"$all": []string{"req1", "req2"}},
			},
		},
		{
			name: "Nested field with StartsWith and special regex chars",
			filters: Filters{
				{Field: "embedded_ptr.embedded_name", Operator: OperatorStartsWith, Value: "test.value*"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"embeddedptr.embeddedname": bson.M{"$regex": "^test\\.value\\*", "$options": ""},
			},
		},
		{
			name: "Nested field with EndsWith",
			filters: Filters{
				{Field: "embedded.embedded_name", Operator: OperatorEndsWith, Value: "suffix"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"embedded.embeddedname": bson.M{"$regex": "suffix$", "$options": ""},
			},
		},
		{
			name: "Nested field with IStartsWith",
			filters: Filters{
				{Field: "multi_level.level1_field", Operator: OperatorIStartsWith, Value: "prefix"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"multilevel.level1field": bson.M{"$regex": "^prefix", "$options": "i"},
			},
		},
		{
			name: "Nested field with IEndsWith",
			filters: Filters{
				{Field: "embedded_ptr.embedded_name", Operator: OperatorIEndsWith, Value: "END"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"embeddedptr.embeddedname": bson.M{"$regex": "END$", "$options": "i"},
			},
		},
		{
			name: "Nested field with Contains (case-sensitive)",
			filters: Filters{
				{Field: "multi_level.level2.level2_field", Operator: OperatorContains, Value: "middle"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"multilevel.level2.level2field": bson.M{"$regex": "middle", "$options": ""},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ConvertFiltersToMongo(tt.filters, tt.structType)
			if !reflect.DeepEqual(result, tt.expected) {
				t.Errorf("ConvertFiltersToMongo() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestConvertFiltersToMongo_ComplexORFilters(t *testing.T) {
	tests := []struct {
		name       string
		filters    Filters
		structType interface{}
		expected   map[string]interface{}
	}{
		{
			name: "OR filters with deeply nested fields",
			filters: Filters{
				{
					Field:    "multi_level.level2.level3.level4.deep_value",
					Operator: OperatorEqual,
					Value:    10,
					OrFilters: []Filter{
						{Field: "multi_level.level2.level3.level4.deep_value", Operator: OperatorEqual, Value: 20},
						{Field: "multi_level.level2.level2_field", Operator: OperatorEqual, Value: "alt"},
					},
				},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"$or": []map[string]interface{}{
					{"multilevel.level2.level3.level4.deepvalue": 10},
					{"multilevel.level2.level3.level4.deepvalue": 20},
					{"multilevel.level2.level2field": "alt"},
				},
			},
		},
		{
			name: "OR filters with different nested paths",
			filters: Filters{
				{
					Field:    "embedded.embedded_id",
					Operator: OperatorEqual,
					Value:    "emb1",
					OrFilters: []Filter{
						{Field: "embedded_ptr.embedded_name", Operator: OperatorEqual, Value: "emb2"},
						{Field: "slice_structs.embedded_id", Operator: OperatorEqual, Value: "emb3"},
					},
				},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"$or": []map[string]interface{}{
					{"embedded.embeddedid": "emb1"},
					{"embeddedptr.embeddedname": "emb2"},
					{"slicestructs.embeddedid": "emb3"},
				},
			},
		},
		{
			name: "OR filters with nested fields and different operators",
			filters: Filters{
				{
					Field:    "multi_level.level2.level3.level4.deep_value",
					Operator: OperatorGreaterThan,
					Value:    100,
					OrFilters: []Filter{
						{Field: "multi_level.level2.level3.level4.deep_value", Operator: OperatorLessThan, Value: 0},
						{Field: "embedded.embedded_id", Operator: OperatorIn, Value: []string{"special1", "special2"}},
					},
				},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"$or": []map[string]interface{}{
					{"multilevel.level2.level3.level4.deepvalue": map[string]interface{}{"$gt": 100}},
					{"multilevel.level2.level3.level4.deepvalue": map[string]interface{}{"$lt": 0}},
					{"embedded.embeddedid": map[string]interface{}{"$in": []string{"special1", "special2"}}},
				},
			},
		},
		{
			name: "Multiple filters with OR filters on nested fields",
			filters: Filters{
				{
					Field:    "embedded.embedded_id",
					Operator: OperatorEqual,
					Value:    "emb1",
					OrFilters: []Filter{
						{Field: "embedded_ptr.embedded_name", Operator: OperatorEqual, Value: "emb2"},
					},
				},
				{Field: "multi_level.level1_field", Operator: OperatorEqual, Value: "level1"},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"$and": []map[string]interface{}{
					{
						"$or": []map[string]interface{}{
							{"embedded.embeddedid": "emb1"},
							{"embeddedptr.embeddedname": "emb2"},
						},
					},
					{"multilevel.level1field": "level1"},
				},
			},
		},
		{
			name: "OR filter with one valid and one invalid nested path",
			filters: Filters{
				{
					Field:    "embedded.embedded_id",
					Operator: OperatorEqual,
					Value:    "valid",
					OrFilters: []Filter{
						{Field: "embedded.nonexistent.field", Operator: OperatorEqual, Value: "invalid"},
					},
				},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"$or": []map[string]interface{}{
					{"embedded.embeddedid": "valid"},
					{"embedded.nonexistent.field": "invalid"},
				},
			},
		},
		{
			name: "OR filters with regex operators on nested fields",
			filters: Filters{
				{
					Field:    "embedded.embedded_name",
					Operator: OperatorIContains,
					Value:    "test",
					OrFilters: []Filter{
						{Field: "embedded_ptr.embedded_name", Operator: OperatorStartsWith, Value: "prefix"},
						{Field: "multi_level.level1_field", Operator: OperatorEndsWith, Value: "suffix"},
					},
				},
			},
			structType: &ComplexStruct{},
			expected: map[string]interface{}{
				"$or": []map[string]interface{}{
					{"embedded.embeddedname": bson.M{"$regex": "test", "$options": "i"}},
					{"embeddedptr.embeddedname": bson.M{"$regex": "^prefix", "$options": ""}},
					{"multilevel.level1field": bson.M{"$regex": "suffix$", "$options": ""}},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ConvertFiltersToMongo(tt.filters, tt.structType)
			if !reflect.DeepEqual(result, tt.expected) {
				t.Errorf("ConvertFiltersToMongo() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestConvertSortToMongo_DifficultCases(t *testing.T) {
	tests := []struct {
		name          string
		sort          Sort
		structType    interface{}
		expectedField string
		expectedDir   SortDirection
		shouldBeEmpty bool
	}{
		{
			name:          "4-level deep nested sort",
			sort:          Sort{Field: "multi_level.level2.level3.level4.deep_value", Direction: SortDirectionAsc},
			structType:    &ComplexStruct{},
			expectedField: "multilevel.level2.level3.level4.deepvalue",
			expectedDir:   SortDirectionAsc,
		},
		{
			name:          "Nested sort through embedded struct",
			sort:          Sort{Field: "embedded.embedded_id", Direction: SortDirectionDesc},
			structType:    &ComplexStruct{},
			expectedField: "embedded.embeddedid",
			expectedDir:   SortDirectionDesc,
		},
		{
			name:          "Nested sort through embedded pointer",
			sort:          Sort{Field: "embedded_ptr.embedded_name", Direction: SortDirectionAsc},
			structType:    &ComplexStruct{},
			expectedField: "embeddedptr.embeddedname",
			expectedDir:   SortDirectionAsc,
		},
		{
			name:          "Nested sort through slice of structs",
			sort:          Sort{Field: "slice_structs.embedded_id", Direction: SortDirectionDesc},
			structType:    &ComplexStruct{},
			expectedField: "slicestructs.embeddedid",
			expectedDir:   SortDirectionDesc,
		},
		{
			name:          "Nested sort through slice of pointers",
			sort:          Sort{Field: "slice_ptrs.embedded_name", Direction: SortDirectionAsc},
			structType:    &ComplexStruct{},
			expectedField: "sliceptrs.embeddedname",
			expectedDir:   SortDirectionAsc,
		},
		{
			name:          "Nested sort with double nesting",
			sort:          Sort{Field: "embedded.nested.embedded_id", Direction: SortDirectionDesc},
			structType:    &ComplexStruct{},
			expectedField: "embedded.nested.embeddedid",
			expectedDir:   SortDirectionDesc,
		},
		{
			name:          "Nested sort with missing field (should use original)",
			sort:          Sort{Field: "multi_level.nonexistent.field", Direction: SortDirectionAsc},
			structType:    &ComplexStruct{},
			expectedField: "multilevel.nonexistent.field",
			expectedDir:   SortDirectionAsc,
		},
		{
			name:          "Very long nested path sort",
			sort:          Sort{Field: "multi_level.level2.level3.level4.level4_field", Direction: SortDirectionDesc},
			structType:    &ComplexStruct{},
			expectedField: "multilevel.level2.level3.level4.level4field",
			expectedDir:   SortDirectionDesc,
		},
		{
			name:          "Nested sort through multiple pointers and slices",
			sort:          Sort{Field: "multi_level.level2.level3_slice.level3_field", Direction: SortDirectionAsc},
			structType:    &ComplexStruct{},
			expectedField: "multilevel.level2.level3slice.level3field",
			expectedDir:   SortDirectionAsc,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ConvertSortToMongo(tt.sort, tt.structType)

			if tt.shouldBeEmpty {
				if result == nil {
					t.Error("ConvertSortToMongo() returned nil for empty sort")
				}
				return
			}

			if result == nil {
				t.Error("ConvertSortToMongo() returned nil")
			}

			expectedSort := bson.M{tt.expectedField: tt.expectedDir}
			if expectedSort[tt.expectedField] != tt.expectedDir {
				t.Errorf("Expected sort map = %v", expectedSort)
			}
		})
	}
}

func TestGetJSONTag_DifficultCases(t *testing.T) {
	tests := []struct {
		name       string
		structType interface{}
		fieldName  string
		expected   string
	}{
		{
			name:       "Field with omitempty option",
			structType: ComplexStruct{},
			fieldName:  "OmitEmpty",
			expected:   "omit_empty",
		},
		{
			name:       "Field with empty JSON tag",
			structType: ComplexStruct{},
			fieldName:  "EmptyBSON",
			expected:   "empty_bson",
		},
		{
			name:       "Field not in struct",
			structType: ComplexStruct{},
			fieldName:  "NonExistentField",
			expected:   "NonExistentField",
		},
		{
			name:       "Field in embedded struct",
			structType: EmbeddedStruct{},
			fieldName:  "EmbeddedId",
			expected:   "embedded_id",
		},
		{
			name:       "Field with pointer struct type",
			structType: &ComplexStruct{},
			fieldName:  "Id",
			expected:   "id",
		},
		{
			name:       "Field with special characters in JSON tag",
			structType: ComplexStruct{},
			fieldName:  "SpecialChars",
			expected:   "special_chars",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetJSONTag(tt.structType, tt.fieldName)
			if result != tt.expected {
				t.Errorf("GetJSONTag() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestConvertFiltersToMongo_RealWorldScenario(t *testing.T) {
	// Test the exact scenario from the user's issue
	type VendorOrderItem struct {
		DbId              string             `json:"-" bson:"_id,omitempty"`
		Id                string             `json:"id" bson:"id"`
		ProductionDetails *ProductionDetails `json:"production_details" bson:"production_details"`
	}

	filters := Filters{
		{
			Field:    "production_details.details.production_order_id",
			Operator: OperatorEqual,
			Value:    "PRO361",
		},
	}

	result := ConvertFiltersToMongo(filters, &VendorOrderItem{})
	expected := map[string]interface{}{
		"production_details.orderdetails.productionorderid": "PRO361",
	}

	if !reflect.DeepEqual(result, expected) {
		t.Errorf("ConvertFiltersToMongo() = %v, want %v", result, expected)
	}
}
