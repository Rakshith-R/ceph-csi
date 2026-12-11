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
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
)

func TestParseXattrInt64(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    int64
		wantErr bool
	}{
		{name: "plain integer", input: "42", want: 42},
		{name: "trailing newline", input: "42\n", want: 42},
		{name: "surrounding whitespace", input: "  42\r\n", want: 42},
		{name: "zero", input: "0", want: 0},
		{name: "garbage", input: "not-a-number", wantErr: true},
		{name: "empty", input: "", wantErr: true},
		{name: "negative", input: "-5", want: -5},
		{name: "float", input: "1.5", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseXattrInt64([]byte(tc.input))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for input %q, got %d", tc.input, got)
				}

				return
			}
			if err != nil {
				t.Fatalf("unexpected error for input %q: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("expected %d, got %d", tc.want, got)
			}
		})
	}
}

func TestBuildInodesUsage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		rfiles   int64
		maxFiles int64
		want     *csi.VolumeUsage
	}{
		{
			name:     "normal",
			rfiles:   10,
			maxFiles: 100,
			want: &csi.VolumeUsage{
				Available: 90,
				Total:     100,
				Used:      10,
				Unit:      csi.VolumeUsage_INODES,
			},
		},
		{
			name:     "used greater than total clamps available to zero",
			rfiles:   150,
			maxFiles: 100,
			want: &csi.VolumeUsage{
				Available: 0,
				Total:     100,
				Used:      150,
				Unit:      csi.VolumeUsage_INODES,
			},
		},
		{
			name:     "maxFiles zero returns nil",
			rfiles:   10,
			maxFiles: 0,
			want:     nil,
		},
		{
			name:     "negative maxFiles returns nil",
			rfiles:   10,
			maxFiles: -1,
			want:     nil,
		},
		{
			name:     "negative rfiles returns nil",
			rfiles:   -1,
			maxFiles: 100,
			want:     nil,
		},
		{
			name:     "equal used and total",
			rfiles:   100,
			maxFiles: 100,
			want: &csi.VolumeUsage{
				Available: 0,
				Total:     100,
				Used:      100,
				Unit:      csi.VolumeUsage_INODES,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := buildInodesUsage(tc.rfiles, tc.maxFiles)
			if tc.want == nil {
				if got != nil {
					t.Fatalf("expected nil, got %+v", got)
				}

				return
			}
			if got == nil {
				t.Fatalf("expected %+v, got nil", tc.want)
			}
			if got.Available != tc.want.Available || got.Total != tc.want.Total ||
				got.Used != tc.want.Used || got.Unit != tc.want.Unit {
				t.Fatalf("expected %+v, got %+v", tc.want, got)
			}
		})
	}
}

func TestInodesUsageFromXattrs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		rfilesRaw   string
		maxFilesRaw string
		wantNil     bool
		wantUsed    int64
		wantTotal   int64
		wantAvail   int64
	}{
		{name: "valid values", rfilesRaw: "7\n", maxFilesRaw: "50\n", wantUsed: 7, wantTotal: 50, wantAvail: 43},
		{name: "garbage rfiles", rfilesRaw: "abc", maxFilesRaw: "50", wantNil: true},
		{name: "garbage maxFiles", rfilesRaw: "7", maxFilesRaw: "abc", wantNil: true},
		{name: "zero maxFiles", rfilesRaw: "7", maxFilesRaw: "0", wantNil: true},
		{name: "empty maxFiles", rfilesRaw: "7", maxFilesRaw: "", wantNil: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := inodesUsageFromXattrs([]byte(tc.rfilesRaw), []byte(tc.maxFilesRaw))
			if tc.wantNil {
				if got != nil {
					t.Fatalf("expected nil, got %+v", got)
				}

				return
			}
			if got == nil {
				t.Fatalf("expected usage, got nil")
			}
			if got.Used != tc.wantUsed || got.Total != tc.wantTotal || got.Available != tc.wantAvail {
				t.Fatalf("expected used=%d total=%d avail=%d, got %+v",
					tc.wantUsed, tc.wantTotal, tc.wantAvail, got)
			}
			if got.Unit != csi.VolumeUsage_INODES {
				t.Fatalf("expected INODES unit, got %v", got.Unit)
			}
		})
	}
}
