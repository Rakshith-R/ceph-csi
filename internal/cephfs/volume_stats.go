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
// count (rfiles) and the configured quota (maxFiles). It returns nil when
// the values are not usable (maxFiles <= 0 or a negative rfiles).
// Available is clamped to >= 0.
func buildInodesUsage(rfiles, maxFiles int64) *csi.VolumeUsage {
	if maxFiles <= 0 || rfiles < 0 {
		return nil
	}

	available := maxFiles - rfiles
	if available < 0 {
		available = 0
	}

	return &csi.VolumeUsage{
		Available: available,
		Total:     maxFiles,
		Used:      rfiles,
		Unit:      csi.VolumeUsage_INODES,
	}
}

// inodesUsageFromXattrs parses the raw xattr values for ceph.dir.rfiles and
// ceph.quota.max_files and builds an INODES VolumeUsage. Returns nil when
// either value is missing, unparseable or invalid.
func inodesUsageFromXattrs(rfilesRaw, maxFilesRaw []byte) *csi.VolumeUsage {
	maxFiles, err := parseXattrInt64(maxFilesRaw)
	if err != nil {
		return nil
	}

	rfiles, err := parseXattrInt64(rfilesRaw)
	if err != nil {
		return nil
	}

	return buildInodesUsage(rfiles, maxFiles)
}

// readInodesUsage reads the CephFS quota xattrs from targetPath and returns
// an INODES VolumeUsage when ceph.quota.max_files is set to a positive,
// readable value and ceph.dir.rfiles is readable and parseable. Otherwise it
// returns nil and the caller should omit the INODES entry.
func readInodesUsage(ctx context.Context, targetPath string) *csi.VolumeUsage {
	maxFilesRaw, err := xattr.Get(targetPath, "ceph.quota.max_files")
	if err != nil {
		// the quota is not set on this directory, nothing to report
		if !errors.Is(err, syscall.ENODATA) {
			log.WarningLog(ctx, "failed to read ceph.quota.max_files xattr on %q: %v", targetPath, err)
		}

		return nil
	}

	rfilesRaw, err := xattr.Get(targetPath, "ceph.dir.rfiles")
	if err != nil {
		log.WarningLog(ctx, "failed to read ceph.dir.rfiles xattr on %q: %v", targetPath, err)

		return nil
	}

	usage := inodesUsageFromXattrs(rfilesRaw, maxFilesRaw)
	if usage == nil {
		log.WarningLog(ctx,
			"failed to build inodes usage for %q: unparseable or invalid xattr values (rfiles=%q, max_files=%q)",
			targetPath, strings.TrimSpace(string(rfilesRaw)), strings.TrimSpace(string(maxFilesRaw)))
	}

	return usage
}
