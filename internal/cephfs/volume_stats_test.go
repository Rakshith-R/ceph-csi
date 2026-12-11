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
			t.Parallel()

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
			name:     "quota set",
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
			name:     "maxFiles zero emits used only",
			rfiles:   10,
			maxFiles: 0,
			want: &csi.VolumeUsage{
				Used: 10,
				Unit: csi.VolumeUsage_INODES,
			},
		},
		{
			name:     "negative maxFiles emits used only",
			rfiles:   10,
			maxFiles: -1,
			want: &csi.VolumeUsage{
				Used: 10,
				Unit: csi.VolumeUsage_INODES,
			},
		},
		{
			name:     "negative rfiles returns nil",
			rfiles:   -1,
			maxFiles: 100,
			want:     nil,
		},
		{
			name:     "zero rfiles with quota",
			rfiles:   0,
			maxFiles: 100,
			want: &csi.VolumeUsage{
				Available: 100,
				Total:     100,
				Used:      0,
				Unit:      csi.VolumeUsage_INODES,
			},
		},
		{
			name:     "zero rfiles without quota",
			rfiles:   0,
			maxFiles: 0,
			want: &csi.VolumeUsage{
				Used: 0,
				Unit: csi.VolumeUsage_INODES,
			},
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
			t.Parallel()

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
			if got.GetAvailable() != tc.want.GetAvailable() || got.GetTotal() != tc.want.GetTotal() ||
				got.GetUsed() != tc.want.GetUsed() || got.GetUnit() != tc.want.GetUnit() {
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
		{name: "quota set", rfilesRaw: "7\n", maxFilesRaw: "50\n", wantUsed: 7, wantTotal: 50, wantAvail: 43},
		{name: "quota unset emits used only", rfilesRaw: "7", maxFilesRaw: "", wantUsed: 7},
		{name: "zero maxFiles emits used only", rfilesRaw: "7", maxFilesRaw: "0", wantUsed: 7},
		{name: "negative maxFiles emits used only", rfilesRaw: "7", maxFilesRaw: "-100", wantUsed: 7},
		{name: "garbage maxFiles emits used only", rfilesRaw: "7", maxFilesRaw: "abc", wantUsed: 7},
		{name: "garbage rfiles", rfilesRaw: "abc", maxFilesRaw: "50", wantNil: true},
		{name: "empty rfiles", rfilesRaw: "", maxFilesRaw: "50", wantNil: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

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
			if got.GetUsed() != tc.wantUsed || got.GetTotal() != tc.wantTotal || got.GetAvailable() != tc.wantAvail {
				t.Fatalf("expected used=%d total=%d avail=%d, got %+v",
					tc.wantUsed, tc.wantTotal, tc.wantAvail, got)
			}
			if got.GetUnit() != csi.VolumeUsage_INODES {
				t.Fatalf("expected INODES unit, got %v", got.GetUnit())
			}
		})
	}
}
