# A good file

```go
pager := client.ManagedObjects.ListAll(ctx, managedobjects.ListOptions{})
for item, err := range pager.Items() {
    if err != nil {
        return err
    }
    fmt.Println(item.ID())
}
```

```go
// not Go
GET /inventory/managedObjects
```
