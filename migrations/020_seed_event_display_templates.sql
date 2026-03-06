-- Seed event_display_templates config
-- Each template defines how to render a specific event type in the UI.
-- Templates are matched in order — first match wins (prefix or exact).
INSERT INTO psim_config (key, value, updated_at)
VALUES ('event_display_templates', '{
  "templates": [
    {
      "id":         "camera-lpr-blacklist",
      "name":       "LPR - Blacklisted Vehicle",
      "match":      "exact",
      "event_type": "camera.lpr_alert",
      "visual":     "plate",
      "image_field": "snapshot_url",
      "fields": [
        {"key": "plate_number",    "label": "Plate",    "primary": true},
        {"key": "plate_province",  "label": "Province"},
        {"key": "vehicle_type",    "label": "Vehicle",  "format": "capitalize"},
        {"key": "color",           "label": "Color",    "format": "capitalize"},
        {"key": "confidence",      "label": "Confidence","format": "percent"},
        {"key": "blacklist_reason","label": "Reason",   "badge": "danger", "format": "capitalize"}
      ]
    },
    {
      "id":         "camera-lpr-vip",
      "name":       "LPR - VIP Vehicle",
      "match":      "exact",
      "event_type": "camera.lpr_vip",
      "visual":     "plate",
      "image_field": "snapshot_url",
      "fields": [
        {"key": "plate_number",  "label": "Plate",   "primary": true},
        {"key": "vip_name",      "label": "VIP",     "badge": "vip"},
        {"key": "vehicle_type",  "label": "Vehicle", "format": "capitalize"},
        {"key": "escort_required","label": "Escort", "format": "bool"}
      ]
    },
    {
      "id":         "camera-weapon",
      "name":       "Weapon Detected",
      "match":      "exact",
      "event_type": "camera.weapon_detected",
      "visual":     "camera",
      "image_field": "snapshot_url",
      "fields": [
        {"key": "object_type",         "label": "Object",    "format": "capitalize", "badge": "danger"},
        {"key": "confidence",          "label": "Confidence","format": "percent"},
        {"key": "camera_id",           "label": "Camera"},
        {"key": "person_description",  "label": "Description"}
      ]
    },
    {
      "id":         "camera-generic",
      "name":       "Camera Event",
      "match":      "prefix",
      "event_type": "camera.",
      "visual":     "camera",
      "image_field": "snapshot_url",
      "fields": [
        {"key": "camera_id",    "label": "Camera"},
        {"key": "object_type",  "label": "Detected", "format": "capitalize", "badge": "warning"},
        {"key": "confidence",   "label": "Confidence","format": "percent"},
        {"key": "duration_minutes","label": "Duration","format": "minutes"}
      ]
    },
    {
      "id":         "access-denied",
      "name":       "Access Denied",
      "match":      "exact",
      "event_type": "access.denied",
      "visual":     "access",
      "fields": [
        {"key": "door",          "label": "Door"},
        {"key": "card_id",       "label": "Card"},
        {"key": "employee_name", "label": "Person"},
        {"key": "reason",        "label": "Reason",  "badge": "danger"}
      ],
      "status": "denied"
    },
    {
      "id":         "access-restricted",
      "name":       "Restricted Zone Breach",
      "match":      "exact",
      "event_type": "access.restricted_zone",
      "visual":     "access",
      "fields": [
        {"key": "zone",          "label": "Zone"},
        {"key": "employee_name", "label": "Person"},
        {"key": "card_id",       "label": "Card"}
      ],
      "status": "denied"
    },
    {
      "id":         "access-granted",
      "name":       "Access Granted",
      "match":      "exact",
      "event_type": "access.granted",
      "visual":     "access",
      "fields": [
        {"key": "door",          "label": "Door"},
        {"key": "employee_name", "label": "Person"},
        {"key": "card_id",       "label": "Card"}
      ],
      "status": "granted"
    },
    {
      "id":         "sensor-temperature",
      "name":       "Temperature Alert",
      "match":      "exact",
      "event_type": "sensor.temperature_alert",
      "visual":     "sensor",
      "fields": [
        {"key": "current_celsius",   "label": "Current", "format": "celsius", "primary": true},
        {"key": "threshold_celsius", "label": "Threshold","format": "celsius"},
        {"key": "sensor_id",         "label": "Sensor"},
        {"key": "rack",              "label": "Rack"},
        {"key": "hvac_status",       "label": "HVAC",    "badge": "warning", "format": "capitalize"}
      ]
    },
    {
      "id":         "sensor-generic",
      "name":       "Sensor Event",
      "match":      "prefix",
      "event_type": "sensor.",
      "visual":     "sensor",
      "fields": [
        {"key": "value",      "label": "Value",  "primary": true},
        {"key": "unit",       "label": "Unit"},
        {"key": "sensor_id",  "label": "Sensor"},
        {"key": "area",       "label": "Area"},
        {"key": "status",     "label": "Status", "badge": "status", "format": "capitalize"}
      ]
    },
    {
      "id":         "alarm-generic",
      "name":       "Alarm Event",
      "match":      "prefix",
      "event_type": "alarm.",
      "visual":     "text",
      "fields": [
        {"key": "zone",        "label": "Zone"},
        {"key": "alarm_type",  "label": "Type",    "format": "capitalize", "badge": "danger"},
        {"key": "sensor",      "label": "Sensor"},
        {"key": "description", "label": "Details"}
      ]
    }
  ]
}', NOW())
ON CONFLICT (key) DO NOTHING;
