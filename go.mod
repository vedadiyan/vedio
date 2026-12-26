module github.com/vedadiyan/vedio

go 1.26.5

require github.com/google/uuid v1.6.0

// Scoped instances have a data race, and circular dependencies never end. Fixed in v1.1.0.
retract v1.0.0
