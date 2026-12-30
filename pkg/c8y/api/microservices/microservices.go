package microservices

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core/artifact" //nolint:misspell
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
)

// DeployOptions are the options to deploy a microservice from a zip or a
// manifest.
type DeployOptions struct {
	File         string
	Availability types.ApplicationAvailability
	ContextPath  string
	ResourceURL  string
	Tenant       string
	// Owner is the tenant which owns the microservice. Only a microservice of
	// this tenant is updated. Defaults to the tenant of the client.
	Owner            string
	SkipSubscription bool
	SkipUpload       bool

	// ManifestPatch changes the manifest (cumulocity.json) of File, e.g. to use
	// other limits for each environment. It is a JSON merge patch, see
	// [PatchManifest]:
	//
	//	ManifestPatch: map[string]any{
	//		"resources": microservices.Resources{CPU: "0.5", Memory: "1Gi"},
	//	},
	//
	// File itself is not changed: a copy with the new manifest is uploaded from
	// the temporary folder, which needs as much free space as the zip file has.
	// A manifest which is missing or invalid is an error then, and nothing is
	// sent. Without an upload only the roles of the changed manifest are used.
	//
	// The platform applies the new values to a microservice which is running,
	// also when the version stays the same: it replaces the instances.
	ManifestPatch any
}

// getApplicationDetails returns the application which Deploy creates. The
// manifest is the changed one, or nil to read it from the file.
func getApplicationDetails(log *slog.Logger, key, name string, opt DeployOptions, manifest []byte) (*model.Microservice, error) {
	// Manifest is a pointer: always allocate it so a missing/invalid manifest does not panic
	app := model.Microservice{Manifest: &model.MicroserviceManifest{}}

	// set default name to the file name
	fileExt := filepath.Ext(opt.File)
	appNameFromFile := artifact.ParseName(opt.File) //nolint:misspell

	// Set application properties

	if manifest != nil {
		if err := json.Unmarshal(manifest, app.Manifest); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidManifest, err)
		}
	} else if strings.HasSuffix(opt.File, ".zip") {
		// Try loading manifest file directly from the zip (without unzipping it)
		log.Info("Trying to detect manifest from a zip file", "path", opt.File)
		if err := GetManifestContents(opt.File, app.Manifest); err != nil {
			log.Info(fmt.Sprintf("Could not find manifest file. Expected %s to contain %s", opt.File, ManifestFile), "err", err)
		}
	} else if opt.File != "" {
		// Assume json (regardless of file type)
		log.Info("Assuming file is json (regardless of file extension)", "path", opt.File)
		byteValue, err := os.ReadFile(opt.File)
		if err != nil {
			return nil, err
		}

		if err := json.Unmarshal(byteValue, app.Manifest); err != nil {
			log.Warn("invalid manifest file. Only json or zip files are accepted", "err", strings.TrimSpace(err.Error()))
		}
	}

	// Set application name using the following preferences (first match wins)
	// 1. Explicit name
	// 2. Name from file (if the given file is not a json file) - as this allows
	//    overriding the app name by just changing the file name (and not requiring to edit it)
	// 3. Name from manifest file
	if app.Manifest.Name != "" {
		app.Name = app.Manifest.Name
	}

	if !strings.EqualFold(fileExt, ".json") && strings.EqualFold(fileExt, ".zip") {
		app.Name = appNameFromFile
	}

	if name != "" {
		app.Name = name
	}

	app.Key = app.Name
	if key != "" {
		app.Key = key
	}

	app.Type = string(types.ApplicationTypeMicroservice)

	if opt.Availability != "" {
		app.Availability = string(opt.Availability)
	}

	app.ContextPath = app.Name
	if opt.ContextPath != "" {
		app.ContextPath = opt.ContextPath
	}

	app.ResourcesURL = "/"
	if opt.ResourceURL != "" {
		app.ResourcesURL = opt.ResourceURL
	}
	return &app, nil
}

// Deploy creates a microservice, or updates the existing one with the same
// name in the current tenant, from a zip file or a manifest (cumulocity.json).
// The key is the application key and the name the name of the microservice;
// each defaults when empty: the name to the name in the manifest or the name
// of the zip file, and the key to the name:
//
//  1. Look for the microservice by name; create it when none exists.
//  2. For a zip file, upload it as the microservice's binary. For any other
//     file the microservice is hosted outside of the platform, so only the
//     roles from the manifest are updated.
//     ManifestPatch changes the manifest for this deployment only.
//  3. Subscribe the tenant (opt.Tenant, default the client's tenant)
//     unless SkipSubscription is set. An existing subscription is not an
//     error.
//
// The result is the microservice; after an upload it is read again, so that it
// has the new version. If that fails, the deployment still succeeded: a warning
// is logged and the result is the microservice from before the upload. Its
// Status is StatusCreated for a new microservice and StatusUpdated for an
// existing one. In a dry run the lookup
// is still sent, so the result shows whether the microservice would be
// created. The create, the upload and the subscription are only reported; the
// id of a new microservice is the placeholder {id} in the later requests. The
// reported upload is File as it is, also with a ManifestPatch; use
// [ReadManifest] and [PatchManifest] to see the changed manifest.
func (s *Service) Deploy(ctx context.Context, key string, name string, opt DeployOptions) op.Result[jsonmodels.Microservice] {
	return op.ExecuteOrDefer(ctx, op.WithMeta(op.WithExecutor(op.Result[jsonmodels.Microservice]{}, func(execCtx context.Context) op.Result[jsonmodels.Microservice] {
		return s.deploy(execCtx, key, name, opt)
	}), "operation", "deployMicroservice"))
}

func (s *Service) deploy(ctx context.Context, key, name string, opt DeployOptions) op.Result[jsonmodels.Microservice] {
	if _, err := os.Stat(opt.File); err != nil {
		return op.Failed[jsonmodels.Microservice](fmt.Errorf("could not read manifest file. path=%s. %w", opt.File, err), false)
	}
	var manifest []byte
	if opt.ManifestPatch != nil {
		original, err := ReadManifest(opt.File)
		if err != nil {
			return op.Failed[jsonmodels.Microservice](err, false)
		}
		if manifest, err = PatchManifest(original, opt.ManifestPatch); err != nil {
			return op.Failed[jsonmodels.Microservice](err, false)
		}
	}
	details, err := getApplicationDetails(s.svc.Log(), key, name, opt, manifest)
	if err != nil {
		return op.Failed[jsonmodels.Microservice](err, false)
	}
	if details == nil || details.Name == "" {
		return op.Failed[jsonmodels.Microservice](errors.New("could not detect the microservice name. Set the name explicitly"), false)
	}

	upload := !opt.SkipUpload && strings.HasSuffix(opt.File, ".zip")
	uploadFile := opt.File
	// before the first request, so that a full disk does not leave a new
	// microservice without a binary
	if upload && manifest != nil && !ctxhelpers.IsDryRun(ctx) {
		copied, remove, err := repackWithManifest(opt.File, manifest)
		if err != nil {
			return op.Failed[jsonmodels.Microservice](err, false)
		}
		defer remove()
		uploadFile = copied
	}

	app, created := s.findOrCreate(ctx, details, opt.Owner)
	if app.Err != nil {
		return app
	}
	id, self := app.Data.ID(), app.Data.Self()
	if app.DryRun {
		id = ctxhelpers.DryRunID
		self = ctxhelpers.DryRunURL(app.Request, id)
	}

	result := app
	if upload {
		s.svc.Log().Info("uploading microservice binary", "id", id)
		binary := httpcore.Execute(ctx, s.uploadB(id, core.UploadFileOptions{FilePath: uploadFile}), jsonmodels.NewMicroserviceBinary)
		if binary.Err != nil {
			return op.Failed[jsonmodels.Microservice](fmt.Errorf("failed to upload file. path=%s. %w", opt.File, binary.Err), false)
		}
	} else {
		s.svc.Log().Info("updating microservice roles", "id", id,
			"requiredRoles", strings.Join(details.Manifest.RequiredRoles, ","),
			"roles", strings.Join(details.Manifest.Roles, ","))
		result = httpcore.Execute(ctx, s.updateB(id, &model.Microservice{
			RequiredRoles: details.Manifest.RequiredRoles,
			Roles:         details.Manifest.Roles,
		}), jsonmodels.NewMicroservice)
		if result.Err != nil {
			return result
		}
	}

	if !opt.SkipSubscription {
		s.svc.Log().Info("subscribing to microservice", "id", id)
		if sub := s.Subscribe(ctx, opt.Tenant, self).IgnoreConflict(); sub.Err != nil {
			return op.Failed[jsonmodels.Microservice](fmt.Errorf("failed to subscribe to the microservice. %w", sub.Err), false)
		}
	}

	if ctxhelpers.IsDryRun(ctx) {
		return app
	}
	if upload {
		result.Data = s.readUploaded(ctx, id, app.Data)
	}
	if created {
		result.Status = op.StatusCreated
	} else {
		result.Status = op.StatusUpdated
	}
	return result
}

// readUploaded returns the microservice as it is after an upload, which sets the
// version, the manifest and the roles. Everything is deployed by then, so when
// it cannot be read this is only a warning, and before is returned.
func (s *Service) readUploaded(ctx context.Context, id string, before jsonmodels.Microservice) jsonmodels.Microservice {
	current := s.Get(ctxhelpers.ResolutionContext(ctx), id, GetOptions{})
	if current.Err != nil {
		s.svc.Log().Warn("could not get the microservice after the upload", "id", id, "err", current.Err)
		return before
	}
	return current.Data
}

// findOrCreate returns the microservice with the name which owner (default the
// current tenant) owns, or creates it; the boolean is true when it was created.
// A microservice of another tenant with the same name is never used, as managing
// it (e.g. uploading binaries) is not allowed. The lookup is sent also in a dry
// run.
func (s *Service) findOrCreate(ctx context.Context, details *model.Microservice, owner string) (op.Result[jsonmodels.Microservice], bool) {
	lookupCtx := ctxhelpers.ResolutionContext(ctx)
	if owner == "" && s.svc.Tenant != nil {
		tenant, err := s.svc.Tenant(lookupCtx)
		if err != nil {
			return op.Failed[jsonmodels.Microservice](fmt.Errorf("failed to get the current tenant. %w", err), false), false
		}
		owner = tenant
	}
	found, exists := s.findFirst(lookupCtx, ListOptions{Name: details.Name, Owner: owner})
	if found.Err != nil {
		return found, false
	}
	// guard against a server which ignores the owner filter
	foundOwner := ""
	if exists {
		foundOwner = found.Data.Get("owner.tenant.id").String()
	}
	if exists && found.Data.Exists("id") && (owner == "" || foundOwner == "" || foundOwner == owner) {
		existing := s.Get(lookupCtx, found.Data.ID(), GetOptions{})
		if existing.Err != nil {
			existing.Err = fmt.Errorf("failed to get microservice. %w", existing.Err)
		}
		return existing, false
	}
	// the manifest is only read for the name and the roles: it is not a property
	// of the application which the create request sends
	body := *details
	body.Manifest = nil
	created := s.Create(ctx, CreateOptions{Body: &body})
	if created.Err != nil {
		created.Err = fmt.Errorf("failed to create microservice. %w", created.Err)
	}
	return created, true
}

// GetManifestContents reads the manifest of a microservice (the file named by
// ManifestFile, cumulocity.json) from the zip archive at zipFilename and decodes
// the JSON into contents, which must be a pointer.
func GetManifestContents(zipFilename string, contents any) error {
	reader, err := zip.OpenReader(zipFilename)
	if err != nil {
		return err
	}

	defer reader.Close()

	for _, file := range reader.File {
		// check if the file matches the name for application portfolio xml
		if strings.EqualFold(file.Name, ManifestFile) {
			rc, err := file.Open()
			if err != nil {
				return err
			}

			buf := new(bytes.Buffer)
			if _, err := buf.ReadFrom(rc); err != nil {
				return err
			}

			defer rc.Close()
			if err := json.Unmarshal(buf.Bytes(), &contents); err != nil {
				return err
			}
		}
	}
	return nil
}
