// docs/code/drivebackend.md#ownershipgo

package drivebackend

import (
	"context"
	"strings"

	"github.com/gunesis-game/eventlog/internal/drive"
)

func offerOwnership(ctx context.Context, client *drive.Client, fileID, owner string) error {
	permission, err := client.Share(ctx, fileID, owner, "writer")
	if err != nil {
		return err
	}
	_, err = client.OfferOwnership(ctx, fileID, permission.ID)
	return err
}

func acceptPendingOffers(ctx context.Context, client *drive.Client, owner, root string) error {
	folders := []string{root}
	for len(folders) > 0 {
		folder := folders[0]
		folders = folders[1:]
		children, err := client.List(ctx, quote(folder)+" in parents and trashed = false", "createdTime")
		if err != nil {
			return err
		}
		for _, child := range children {
			if child.IsFolder() {
				folders = append(folders, child.ID)
			}
			if len(child.Owners) > 0 && strings.EqualFold(child.Owners[0].EmailAddress, owner) {
				continue
			}
			if err := acceptOffer(ctx, client, child.ID, owner); err != nil {
				return err
			}
		}
	}
	return nil
}

func acceptOffer(ctx context.Context, client *drive.Client, fileID, owner string) error {
	permissions, err := client.Permissions(ctx, fileID)
	if err != nil {
		return err
	}
	for _, permission := range permissions {
		if permission.PendingOwner && strings.EqualFold(permission.EmailAddress, owner) {
			_, err := client.AcceptOwnership(ctx, fileID, permission.ID)
			return err
		}
	}
	return nil
}
