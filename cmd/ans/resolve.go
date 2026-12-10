package main

import (
	"context"
	"errors"
	"io"

	"github.com/spf13/cobra"

	"github.com/anchor-safe/ans/internal/client"
	"github.com/anchor-safe/ans/internal/resolve"
)

func newResolveCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "resolve",
		Short: "Resolve references in a YAML stream from stdin",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			input, err := io.ReadAll(cmd.InOrStdin())
			if err != nil {
				return err
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			resolver := &resolve.Resolver{Backend: &clientBackend{client: c}}
			out, err := resolver.Process(cmd.Context(), input)
			if err != nil {
				return err
			}
			_, err = cmd.OutOrStdout().Write(out)
			return err
		},
	}
}

type clientBackend struct {
	client *client.Client
}

func (b *clientBackend) Resolve(ctx context.Context, refs []resolve.Ref) (map[string]string, error) {
	request := make([]client.Ref, 0, len(refs))
	for _, ref := range refs {
		request = append(request, client.Ref{Project: ref.Project, Env: ref.Env, Secret: ref.Secret, Field: ref.Field})
	}
	values, err := b.client.Resolve(ctx, request)
	if err != nil {
		var apiErr *client.Error
		if errors.As(err, &apiErr) {
			switch apiErr.Status {
			case 401:
				return nil, &resolve.Error{Code: resolve.CodeUnauthenticated, Message: "the backend rejected the token"}
			case 403:
				return nil, &resolve.Error{
					Code:      resolve.CodeForbidden,
					Message:   "access to one or more references is denied",
					Forbidden: stringList(apiErr.Details, "forbidden"),
				}
			case 404:
				return nil, &resolve.Error{
					Code:    resolve.CodeReferenceNotFound,
					Message: "one or more references were not found",
					Missing: stringList(apiErr.Details, "missing"),
				}
			}
		}
		return nil, &resolve.Error{Code: resolve.CodeBackendUnavailable, Message: err.Error()}
	}
	return values, nil
}

func stringList(details map[string]any, key string) []string {
	raw, ok := details[key]
	if !ok {
		return nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if value, ok := item.(string); ok {
			out = append(out, value)
		}
	}
	return out
}
