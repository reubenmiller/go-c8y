# A bad file

The pipeline takes an iter.Seq2, not an iter.Seq.

```go
names := []string{"sensor-01", "sensor-02"}

ids, err := pipeline.Collect(ctx, slices.Values(names), pipeline.Options{},
    func(ctx context.Context, name string) (string, error) { return name, nil },
)
```
