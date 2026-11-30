package filter

import (
	"reflect"
	"regexp"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"

	commonpb "github.com/giva-jewellery/protos-repository/client/common/v1"
)

type Operator string

const (
	OperatorGreaterThan        Operator = ">"
	OperatorLessThan           Operator = "<"
	OperatorGreaterThanOrEqual Operator = ">="
	OperatorLessThanOrEqual    Operator = "<="
	OperatorEqual              Operator = "=="
	OperatorNotEqual           Operator = "!="
	OperatorIn                 Operator = "in"
	OperatorNotIn              Operator = "!in"
	OperatorContainsAll        Operator = "all"    // Array contains all elements
	OperatorContainsAny        Operator = "any"    // Array contains any of the elements
	OperatorContains           Operator = "like"   // String contains (case-sensitive)
	OperatorIContains          Operator = "ilike"  // String contains (case-insensitive)
	OperatorStartsWith         Operator = "start"  // String starts with (case-sensitive)
	OperatorIStartsWith        Operator = "istart" // String starts with (case-insensitive)
	OperatorEndsWith           Operator = "end"    // String ends with (case-sensitive)
	OperatorIEndsWith          Operator = "iend"   // String ends with (case-insensitive)
)

type Filter struct {
	Field     string      `json:"field"`
	Operator  Operator    `json:"operator"`
	Value     interface{} `json:"value"`
	OrFilters []Filter    `json:"or_filters,omitempty"` // Array of filters to apply OR logic on
}

type SearchRequest struct {
	Filters    Filters `json:"filters"`
	Sort       Sort    `json:"sort"`
	PageNumber int64   `json:"page_number"`
	PageSize   int64   `json:"page_size"`
	GroupBy    string  `json:"group_by,omitempty"`
	RawFilter  bson.M  `json:"raw_filter,omitempty"`
}

type SortDirection int

const (
	SortDirectionAsc  SortDirection = 1
	SortDirectionDesc SortDirection = -1
	SortDirectionNone SortDirection = 0
)

type Sort struct {
	Field     string        `json:"field,omitempty"`
	Direction SortDirection `json:"direction,omitempty"`
}

var NoSort Sort = Sort{
	Field:     "",
	Direction: SortDirectionNone,
}

func (s Sort) IsEmpty() bool {
	return s.Field == ""
}

// getJSONTag extracts the JSON tag for a given field name from a struct using reflection
func GetJSONTag(structType interface{}, fieldName string) string {
	var t reflect.Type
	if reflect.TypeOf(structType).Kind() == reflect.Pointer {
		t = reflect.TypeOf(structType).Elem()
	} else {
		t = reflect.TypeOf(structType)
	}

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)

		// Check if this is the field we're looking for
		if field.Name == fieldName {
			jsonTag := field.Tag.Get("json")
			if jsonTag == "" || jsonTag == "-" {
				return field.Name // fallback to field name if no JSON tag
			}

			// Parse JSON tag (remove options like omitempty)
			jsonFieldName := strings.Split(jsonTag, ",")[0]
			if jsonFieldName == "" {
				return field.Name // fallback to field name
			}

			return jsonFieldName
		}
	}

	return fieldName // fallback to original field name if not found
}

type Filters []Filter

func ConvertFiltersToMongo(filters Filters, structType interface{}) map[string]interface{} {
	var conditions []map[string]interface{}

	for _, filter := range filters {
		// Handle OR filters if present
		if len(filter.OrFilters) > 0 {
			var orConditions []map[string]interface{}

			// Add the main filter to OR conditions
			if filter.Field != "" && filter.Value != nil {
				mainCondition := convertSingleFilter(filter, structType)
				if len(mainCondition) > 0 {
					orConditions = append(orConditions, mainCondition)
				}
			}

			// Add all OrFilters to OR conditions
			for _, orFilter := range filter.OrFilters {
				if orFilter.Field != "" && orFilter.Value != nil {
					orCondition := convertSingleFilter(orFilter, structType)
					if len(orCondition) > 0 {
						orConditions = append(orConditions, orCondition)
					}
				}
			}

			if len(orConditions) > 1 {
				conditions = append(conditions, map[string]interface{}{"$or": orConditions})
			} else if len(orConditions) == 1 {
				conditions = append(conditions, orConditions[0])
			}
		} else {
			// Regular filter without OR logic
			if filter.Field != "" && filter.Value != nil {
				condition := convertSingleFilter(filter, structType)
				if len(condition) > 0 {
					conditions = append(conditions, condition)
				}
			}
		}
	}

	if len(conditions) == 0 {
		return make(map[string]interface{})
	}
	if len(conditions) == 1 {
		return conditions[0]
	}

	return map[string]interface{}{"$and": conditions}
}

// convertFieldPathToBSON converts a nested field path (e.g., "production_details.details.production_order_id")
// to its BSON equivalent by recursively looking into struct types
func convertFieldPathToBSON(fieldPath string, structType interface{}) string {
	// Get the type of the struct
	var t reflect.Type
	if reflect.TypeOf(structType).Kind() == reflect.Pointer {
		t = reflect.TypeOf(structType).Elem()
	} else {
		t = reflect.TypeOf(structType)
	}

	// Split the path by dots
	pathSegments := strings.Split(fieldPath, ".")
	var bsonPath []string

	currentType := t
	for i, segment := range pathSegments {
		if currentType == nil {
			// If we can't resolve the type, fall back to the original segment
			bsonPath = append(bsonPath, segment)
			continue
		}

		// Find the field in the current struct
		field, found := findFieldByJSONTag(currentType, segment)
		if !found {
			// If field not found, use the original segment
			bsonPath = append(bsonPath, segment)
			continue
		}

		// Get BSON tag
		bsonTag := field.Tag.Get("bson")
		var bsonFieldName string
		if bsonTag == "" || bsonTag == "-" {
			// If no BSON tag, use the field name (lowercased)
			bsonFieldName = strings.ToLower(field.Name)
		} else {
			// Parse BSON tag (remove options like omitempty)
			bsonFieldName = strings.Split(bsonTag, ",")[0]
		}

		bsonPath = append(bsonPath, bsonFieldName)

		// If this is not the last segment, get the nested type for the next iteration
		if i < len(pathSegments)-1 {
			fieldType := field.Type
			// Handle pointer types
			if fieldType.Kind() == reflect.Pointer {
				fieldType = fieldType.Elem()
			}
			// Handle slice types
			if fieldType.Kind() == reflect.Slice {
				fieldType = fieldType.Elem()
				// Handle slice of pointers
				if fieldType.Kind() == reflect.Pointer {
					fieldType = fieldType.Elem()
				}
			}
			// Check if it's a struct type
			if fieldType.Kind() == reflect.Struct {
				currentType = fieldType
			} else {
				// Not a struct, can't go deeper
				currentType = nil
			}
		}
	}

	return strings.Join(bsonPath, ".")
}

// findFieldByJSONTag finds a field in a struct by its JSON tag name
func findFieldByJSONTag(structType reflect.Type, jsonTagName string) (reflect.StructField, bool) {
	for i := 0; i < structType.NumField(); i++ {
		field := structType.Field(i)

		// Skip unexported fields
		if !field.IsExported() {
			continue
		}

		// Get JSON tag
		jsonTag := field.Tag.Get("json")
		if jsonTag == "" || jsonTag == "-" {
			// If no JSON tag, check if field name matches (case-insensitive)
			if strings.EqualFold(field.Name, jsonTagName) {
				return field, true
			}
			continue
		}

		// Parse JSON tag (remove options like omitempty)
		jsonFieldName := strings.Split(jsonTag, ",")[0]
		if jsonFieldName == "" {
			// If empty JSON tag, check field name
			if strings.EqualFold(field.Name, jsonTagName) {
				return field, true
			}
			continue
		}

		if jsonFieldName == jsonTagName {
			return field, true
		}
	}

	return reflect.StructField{}, false
}

// convertSingleFilter converts a single filter to MongoDB format
func convertSingleFilter(filter Filter, structType interface{}) map[string]interface{} {
	result := make(map[string]interface{})

	// Convert the field path from JSON tags to BSON tags
	fieldName := convertFieldPathToBSON(filter.Field, structType)

	switch filter.Operator {
	case OperatorEqual:
		result[fieldName] = filter.Value
	case OperatorGreaterThan:
		result[fieldName] = map[string]interface{}{"$gt": filter.Value}
	case OperatorLessThan:
		result[fieldName] = map[string]interface{}{"$lt": filter.Value}
	case OperatorGreaterThanOrEqual:
		result[fieldName] = map[string]interface{}{"$gte": filter.Value}
	case OperatorLessThanOrEqual:
		result[fieldName] = map[string]interface{}{"$lte": filter.Value}
	case OperatorNotEqual:
		result[fieldName] = map[string]interface{}{"$ne": filter.Value}
	case OperatorIn:
		result[fieldName] = map[string]interface{}{"$in": filter.Value}
	case OperatorNotIn:
		result[fieldName] = map[string]interface{}{"$nin": filter.Value}
	case OperatorContainsAll:
		result[fieldName] = map[string]interface{}{"$all": filter.Value}
	case OperatorContainsAny:
		result[fieldName] = map[string]interface{}{"$in": filter.Value}
	case OperatorContains:
		// Case-sensitive contains
		if strVal, ok := filter.Value.(string); ok {
			result[fieldName] = bson.M{"$regex": strVal, "$options": ""}
		}
	case OperatorIContains:
		// Case-insensitive contains
		if strVal, ok := filter.Value.(string); ok {
			result[fieldName] = bson.M{"$regex": strVal, "$options": "i"}
		}
	case OperatorStartsWith:
		// Starts with (case-sensitive)
		if strVal, ok := filter.Value.(string); ok {
			result[fieldName] = bson.M{"$regex": "^" + regexp.QuoteMeta(strVal), "$options": ""}
		}
	case OperatorIStartsWith:
		// Starts with (case-insensitive)
		if strVal, ok := filter.Value.(string); ok {
			result[fieldName] = bson.M{"$regex": "^" + regexp.QuoteMeta(strVal), "$options": "i"}
		}
	case OperatorEndsWith:
		// Ends with (case-sensitive)
		if strVal, ok := filter.Value.(string); ok {
			result[fieldName] = bson.M{"$regex": regexp.QuoteMeta(strVal) + "$", "$options": ""}
		}
	case OperatorIEndsWith:
		// Ends with (case-insensitive)
		if strVal, ok := filter.Value.(string); ok {
			result[fieldName] = bson.M{"$regex": regexp.QuoteMeta(strVal) + "$", "$options": "i"}
		}
	}

	return result
}

func ConvertSortToMongo(sort Sort, structType interface{}) *options.FindOptions {
	if sort.IsEmpty() {
		return options.Find()
	}

	// Convert the field path from JSON tags to BSON tags
	fieldName := convertFieldPathToBSON(sort.Field, structType)

	// Use bson.D (ordered) instead of bson.M to ensure consistent sort order
	// This is important for stable pagination
	return options.Find().SetSort(bson.D{{Key: fieldName, Value: sort.Direction}})
}

func ConvertProtoFilterOperatorToMongo(operator commonpb.Operator) Operator {
	switch operator {
	case commonpb.Operator_OPERATOR_GREATER_THAN:
		return OperatorGreaterThan
	case commonpb.Operator_OPERATOR_LESS_THAN:
		return OperatorLessThan
	case commonpb.Operator_OPERATOR_GREATER_THAN_OR_EQUAL:
		return OperatorGreaterThanOrEqual
	case commonpb.Operator_OPERATOR_LESS_THAN_OR_EQUAL:
		return OperatorLessThanOrEqual
	case commonpb.Operator_OPERATOR_EQUAL:
		return OperatorEqual
	case commonpb.Operator_OPERATOR_NOT_EQUAL:
		return OperatorNotEqual
	case commonpb.Operator_OPERATOR_IN:
		return OperatorIn
	case commonpb.Operator_OPERATOR_NOT_IN:
		return OperatorNotIn
	case commonpb.Operator_OPERATOR_CONTAINS_ALL:
		return OperatorContainsAll
	case commonpb.Operator_OPERATOR_CONTAINS_ANY:
		return OperatorContainsAny
	case commonpb.Operator_OPERATOR_CONTAINS:
		return OperatorContains
	case commonpb.Operator_OPERATOR_ICONTAINS:
		return OperatorIContains
	case commonpb.Operator_OPERATOR_STARTS_WITH:
		return OperatorStartsWith
	case commonpb.Operator_OPERATOR_ISTARTS_WITH:
		return OperatorIStartsWith
	case commonpb.Operator_OPERATOR_ENDS_WITH:
		return OperatorEndsWith
	case commonpb.Operator_OPERATOR_IENDS_WITH:
		return OperatorIEndsWith
	default:
		return OperatorEqual
	}
}

func ConvertMongoFilterOperatorToProto(operator Operator) commonpb.Operator {
	switch operator {
	case OperatorGreaterThan:
		return commonpb.Operator_OPERATOR_GREATER_THAN
	case OperatorLessThan:
		return commonpb.Operator_OPERATOR_LESS_THAN
	case OperatorGreaterThanOrEqual:
		return commonpb.Operator_OPERATOR_GREATER_THAN_OR_EQUAL
	case OperatorLessThanOrEqual:
		return commonpb.Operator_OPERATOR_LESS_THAN_OR_EQUAL
	case OperatorEqual:
		return commonpb.Operator_OPERATOR_EQUAL
	case OperatorNotEqual:
		return commonpb.Operator_OPERATOR_NOT_EQUAL
	case OperatorIn:
		return commonpb.Operator_OPERATOR_IN
	case OperatorNotIn:
		return commonpb.Operator_OPERATOR_NOT_IN
	case OperatorContainsAll:
		return commonpb.Operator_OPERATOR_CONTAINS_ALL
	case OperatorContainsAny:
		return commonpb.Operator_OPERATOR_CONTAINS_ANY
	case OperatorContains:
		return commonpb.Operator_OPERATOR_CONTAINS
	case OperatorIContains:
		return commonpb.Operator_OPERATOR_ICONTAINS
	case OperatorStartsWith:
		return commonpb.Operator_OPERATOR_STARTS_WITH
	case OperatorIStartsWith:
		return commonpb.Operator_OPERATOR_ISTARTS_WITH
	case OperatorEndsWith:
		return commonpb.Operator_OPERATOR_ENDS_WITH
	case OperatorIEndsWith:
		return commonpb.Operator_OPERATOR_IENDS_WITH
	default:
		return commonpb.Operator_OPERATOR_EQUAL
	}
}
