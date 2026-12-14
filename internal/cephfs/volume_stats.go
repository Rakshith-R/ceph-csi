/*
Copyright 2026 The Ceph-CSI Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package cephfs

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"syscall"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/pkg/xattr"

	"github.com/ceph/ceph-csi/internal/util/log"
)

// parseXattrInt64 parses an ASCII integer xattr value, tolerating
// trailing whitespace and newlines.
func parseXattrInt64(value []byte) (int64, error) {
	return strconv.ParseInt(strings.TrimSpace(string(value)), 10, 64)
}

// buildInodesUsage builds an INODES VolumeUsage from the recursive file
// count (rfiles) and the configured quota (maxFiles). Used is always
// reported from rfiles; Total and Available are set only when maxFiles
// is positive (proto3 scalar fields cannot be omitted). It returns nil
// when rfiles is negative. Available is clamped to >= 0.
func buildInodesUsage(rfiles, maxFiles int64) *csi.VolumeUsage {
	if rfiles < 0 {
		return nil
	}

	usage := &csi.VolumeUsage{
		Used: rfiles,
		Unit: csi.VolumeUsage_INODES,
	}
	if maxFiles > 0 {
		usage.Total = maxFiles
		usage.Available = max(maxFiles-rfiles, 0)
	}

	return usage
}

// inodesUsageFromXattrs parses the raw xattr values for ceph.dir.rfiles and
// ceph.quota.max_files and builds an INODES VolumeUsage. Returns nil when
// rfilesRaw is unparsable. A missing or unparsable maxFilesRaw is treated as
// unlimited and only Used is reported.
func inodesUsageFromXattrs(rfilesRaw, maxFilesRaw []byte) *csi.VolumeUsage {
	rfiles, err := parseXattrInt64(rfilesRaw)
	if err != nil {
		return nil
	}

	maxFiles, err := parseXattrInt64(maxFilesRaw)
	if err != nil {
		maxFiles = 0
	}

	return buildInodesUsage(rfiles, maxFiles)
}

// readInodesUsage reads the CephFS quota xattrs from targetPath and returns
// an INODES VolumeUsage. Used is reported from ceph.dir.rfiles whenever it is
// readable and parseable; Total and Available are derived from
// ceph.quota.max_files only when it is set to a positive value. When rfiles
// is unreadable or unparsable it returns nil and the caller should omit the
// INODES entry.
func readInodesUsage(ctx context.Context, targetPath string) *csi.VolumeUsage {
	rfilesRaw, err := xattr.Get(targetPath, "ceph.dir.rfiles")
	if err != nil {
		if !errors.Is(err, syscall.ENODATA) {
			log.WarningLog(ctx, "failed to read ceph.dir.rfiles xattr on %q: %v", targetPath, err)
		}

		return nil
	}

	// a missing or unreadable quota means unlimited, report used only
	maxFilesRaw, err := xattr.Get(targetPath, "ceph.quota.max_files")
	if err != nil && !errors.Is(err, syscall.ENODATA) {
		log.WarningLog(ctx, "failed to read ceph.quota.max_files xattr on %q: %v", targetPath, err)
	}

	usage := inodesUsageFromXattrs(rfilesRaw, maxFilesRaw)
	if usage == nil {
		log.WarningLog(ctx,
			"failed to build inodes usage for %q: unparsable ceph.dir.rfiles value %q",
			targetPath, strings.TrimSpace(string(rfilesRaw)))
	}

	return usage
}
