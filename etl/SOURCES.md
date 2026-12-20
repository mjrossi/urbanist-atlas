# ETL source data — vintage manifest

Pinned upstream sources for the `urbanist-atlas-server etl` pipeline.
Each source is identified by canonical URL, vintage label, and a
sha256 checksum the `download` step verifies. Re-downloading must
produce a file whose sha256 matches the value below, or `download`
fails loudly — the defense against silent upstream changes between
vintages.

The corresponding `etl/sources/` directory is gitignored (see
`.gitignore`); commit the regenerated outputs under `api/seed/`. A
small, committed subset of the **regions** inputs also lives under
[`etl/fixtures/`](./fixtures/README.md) — the CI `seed determinism`
gate (`just seed-check`) regenerates the region files from those
offline, because StatsCan is unreachable from GitHub Actions. Refresh
the fixtures with `just seed-fixtures` whenever you bump a vintage
below.

Design at
[`docs/superpowers/specs/2026-05-19-postal-coverage-design.md`](../docs/superpowers/specs/2026-05-19-postal-coverage-design.md).

## US

The US ETL pulls from **two sources** that play complementary roles in
the `postal_codes_us.csv` pipeline:

- **Primary — Census** (slice #7.5.3). Three Census Bureau reference
  files defining MSAs (`list1_2023`) and mapping ZCTA polygons to
  places + counties (`tab20_zcta520_*`). Resolves the ~33,700 ZIPs
  that exist as ZCTAs (i.e., have a residential / addressable-business
  geographic footprint).
- **Backfill — HUD** (slice #7.5.5). HUD's quarterly USPS ZIP-County
  crosswalk. Resolves the ~9k operational USPS ZIPs that Census ZCTA
  omits: P.O. Box-only ZIPs (no addressable buildings — e.g., 20811
  covering NIH / Walter Reed), single-building ZIPs (corporate /
  federal facilities USPS gave a dedicated ZIP), and APO/FPO military
  ZIPs. HUD is **additive only** — never overrides a ZCTA-source row;
  see [postal-coverage design §Two-source pipeline](../docs/superpowers/specs/2026-05-19-postal-coverage-design.md#two-source-pipeline-zcta--hud--slice-755).

Files live under `etl/sources/us/` (gitignored).

### Census source files (primary)

| File                                  | Vintage          | URL                                                                                                                            | sha256 |
| ------------------------------------- | ---------------- | ------------------------------------------------------------------------------------------------------------------------------ | ------ |
| `list1_2023.xlsx`                     | Census CBSA, July 2023      | https://www2.census.gov/programs-surveys/metro-micro/geographies/reference-files/2023/delineation-files/list1_2023.xlsx       | `952c4b1e78acbb54e6ec9412434b7602fedacbf021736351a63c181bdb753629` |
| `list1_2023.csv`                      | (derived from xlsx)         | (run `etl/scripts/xlsx_to_csv.py list1_2023.xlsx list1_2023.csv`)                                                              | `6ad49da23ac95fe35f6e038e6ebc54b59b071d1503c1bde249d0a585f199b14a` |
| `tab20_zcta520_place20_natl.txt`      | Census ZCTA-to-place, 2020  | https://www2.census.gov/geo/docs/maps-data/data/rel2020/zcta520/tab20_zcta520_place20_natl.txt                                | `698a5dad71ed419411677d0ffd8ecd9331067f59c472cdd239b92c12f698285d` |
| `tab20_zcta520_county20_natl.txt`     | Census ZCTA-to-county, 2020 | https://www2.census.gov/geo/docs/maps-data/data/rel2020/zcta520/tab20_zcta520_county20_natl.txt                               | `3ed41278d637dc249e0323306f68be8a6c234e3090f4de88ef328dee71aeaaaf` |

### HUD source file (backfill)

| File                                  | Vintage          | URL                                                                                                                            | sha256 |
| ------------------------------------- | ---------------- | ------------------------------------------------------------------------------------------------------------------------------ | ------ |
| `hud_zip_county_2026q3.csv`           | HUD USPS ZIP-to-County, 2026-Q3 (derived from HUD's `ZIP-COUNTY_092026.xlsx`) | https://www.huduser.gov/portal/dataset/uspszip-api.html (download requires HUD account; pick the most-recent quarterly release) | `468f0286a2dc677d3c05afc6a777d046da632ad1f0dbc0b79fd48c94ceb84827` |

### HUD download — operator note

The HUD USPS ZIP Crosswalk requires a HUDUser account
(<https://www.huduser.gov/portal/dataset/uspszip-api.html>). The
direct download URL is account-scoped, so we can't pin a canonical
public URL the way Census files allow. On the first download:

1. Sign in to HUDUser, navigate to the *USPS ZIP Code Crosswalk
   Files*, pick the most recent **ZIP-to-County** release (quarterly
   cadence), and save the CSV to
   `etl/sources/us/hud_zip_county_YYYYqN.csv` (replace `YYYYqN` with
   the release label — e.g., `hud_zip_county_2026q3.csv`). HUD offers
   both CSV and XLSX; pick CSV. If you grabbed XLSX, convert with
   `python3 etl/scripts/xlsx_to_csv.py in.xlsx out.csv` before
   continuing. HUD's xlsx names the county column `geoid`; the parser
   accepts either name.
2. Compute the sha256 of the saved file
   (`shasum -a 256 etl/sources/us/hud_zip_county_*.csv`) and paste it
   into the table above plus the `SHA256` field in
   `api/internal/etl/us/us.go`. Commit both edits together.
3. Re-run `urbanist-atlas-server etl regenerate --country=US` to
   produce the updated `api/seed/postal_codes_us.csv` with HUD
   backfill rows (~5–10k net-new rows; ZCTA-source rows unchanged).

Subsequent vintage upgrades follow the same recipe — see *Vintage
upgrade workflow* below.

### Download targeting & the `Optional` flag

`etl download` and `etl regenerate` both take `--target=all|regions|postal`
(default `all`). Each `SourceDescriptor` (in `internal/etl/{us,ca}`)
carries two fields that shape what a targeted run touches:

- **`Optional: true`** — download skips the source with a notice instead
  of failing. Used for HUD, whose URL is an account-gated landing page,
  not a direct file; `etl download US` therefore succeeds fetching only
  the public Census files. `regenerate` already tolerates a missing HUD
  file (it logs and skips the backfill).
- **`Targets: [...]`** — which outputs the source feeds (empty ⇒ all). The
  CA FSA boundary is tagged `[postal]`, so `etl download CA --target
  regions` skips the 155 MB download and `regenerate --country CA
  --target regions` never parses it. The `seed-check` gate relies on
  both: `--target regions` fetches only Census + the 13 MB CA CMA.

License: HUD USPS Crosswalk files are public-domain US-government
data (HUD is a federal agency; works of the US government are not
subject to copyright under 17 U.S.C. § 105). See `LICENSE-DATA` for
attribution recommendation.

### Manual refresh workflow

The Census Bureau publishes the CBSA delineation file in xlsx format
only — no CSV variant — so the workflow has a Python conversion step.

```sh
# 1a. mise install (one time) provisions Python 3.
# 1b. pip install -r etl/scripts/requirements.txt (one time)
#     pulls openpyxl. It's library-only so it doesn't fit mise's
#     pipx backend; the requirements file pins the version instead.

# 2. Fetch upstream files into etl/sources/us/.
mkdir -p etl/sources/us && cd etl/sources/us
curl -O https://www2.census.gov/programs-surveys/metro-micro/geographies/reference-files/2023/delineation-files/list1_2023.xlsx
curl -O https://www2.census.gov/geo/docs/maps-data/data/rel2020/zcta520/tab20_zcta520_place20_natl.txt
curl -O https://www2.census.gov/geo/docs/maps-data/data/rel2020/zcta520/tab20_zcta520_county20_natl.txt
# HUD ZIP-County CSV: download manually via HUDUser portal (account
# required), save as hud_zip_county_YYYYqN.csv (e.g., hud_zip_county_2026q3.csv).
# HUD ships xlsx by default — pick the CSV download option, or convert
# with python3 ../../scripts/xlsx_to_csv.py.

# 3. Convert the xlsx to CSV.
python3 ../../scripts/xlsx_to_csv.py list1_2023.xlsx list1_2023.csv

# 4. Verify checksums against this file. Mismatch = upstream vintage
#    changed; bump the entries above and re-review the generated
#    seed diff.
shasum -a 256 list1_2023.xlsx list1_2023.csv tab20_*.txt hud_zip_county_*.csv

# 5. Run the ETL.
cd ../../../api
go run ./cmd/server etl regenerate --country=US --src=../etl/sources --out=seed
```

Census reference files are in the public domain (17 U.S.C. § 105).
See `LICENSE-DATA` for attribution recommendation.

## CA

Sources pinned by slice #7.5.4. Files live under `etl/sources/ca/`
(gitignored). The Postal Code Conversion File (PCCF, 92-154-X) is
licensed under restricted terms; we sidestep it by using the publicly
licensed FSA and CMA boundary files instead. FSA → CMA mapping is a
per-FSA **max-overlap spatial join** of the two files' polygon
geometry (`api/internal/etl/ca/spatial.go`, issue #81): each FSA
anchors to the CMA it overlaps most by area, resolving all ~41 CMAs.
This replaced an earlier coarse FSA-prefix table that covered only the
seven biggest metros and couldn't separate adjacent CMAs sharing a
prefix (Victoria and Nanaimo are both V9).

| File                              | Vintage          | URL                                                                                                                  | sha256 |
| --------------------------------- | ---------------- | -------------------------------------------------------------------------------------------------------------------- | ------ |
| `lfsa000b21a_e.zip`               | StatsCan FSA boundary, 2021 census | https://www12.statcan.gc.ca/census-recensement/2021/geo/sip-pis/boundary-limites/files-fichiers/lfsa000b21a_e.zip   | `9fd2b6adf66e5716d06f91ebdcdb5d8a4e8b9eeb520f8b4285030d34319959db` |
| `lcma000b21a_e.zip`               | StatsCan CMA boundary, 2021 census | https://www12.statcan.gc.ca/census-recensement/2021/geo/sip-pis/boundary-limites/files-fichiers/lcma000b21a_e.zip   | `a12dd39b3262edb48f9490b435d2f43b0327cc4af7d829f32aebae4d4b9f8fa0` |

The ETL reads both the DBF attribute table (region/province codes) and
the `.shp` polygon geometry (the spatial join, `spatial.go`) directly
from inside each zip — reading in place avoids polluting the repo with
extracted multi-MB artifacts. The FSA `.shp` is the bulk of the zip
(~300MB extracted), read once per postal regenerate; this never runs
in the server, only operator-side ETL.

> **Overlap-floor calibration (re-check on any CA boundary vintage
> bump).** The FSA→CMA join drops sub-threshold boundary slivers via
> `minOverlapFraction` in `spatial.go` (0.1 % of FSA area), calibrated to
> the *2021*-vintage overlap distribution: noise slivers cluster at
> ≤1e-4 % with a completely empty gap up to the ≥0.1 % genuine overlaps,
> so 0.1 % sits in that gap. A new boundary vintage can shift that
> distribution, and **CI cannot catch it** — the golden-determinism test
> runs on synthetic fixtures, and the 296 MB FSA `.shp` is never fetched
> in CI. So when bumping the CA boundary vintage, re-measure the
> best-overlap histogram over the real data, confirm the noise/signal gap
> still brackets 0.1 % (retune the constant if it moved), and only then
> trust the regenerated `postal_codes_ca.csv`.

### Manual refresh workflow

```sh
# 1. mise install (one time) provisions Go.

# 2. Fetch upstream files into etl/sources/ca/.
mkdir -p etl/sources/ca && cd etl/sources/ca
curl -O https://www12.statcan.gc.ca/census-recensement/2021/geo/sip-pis/boundary-limites/files-fichiers/lfsa000b21a_e.zip
curl -O https://www12.statcan.gc.ca/census-recensement/2021/geo/sip-pis/boundary-limites/files-fichiers/lcma000b21a_e.zip

# 3. Verify checksums.
shasum -a 256 *.zip

# 4. Run the ETL.
cd ../../../api
go run ./cmd/server etl regenerate --country=CA --src=../etl/sources --out=seed
```

StatsCan boundary files are released under the Statistics Canada
Open License (attribution required). See `LICENSE-DATA`.

## Vintage upgrade workflow

Bumping a source's vintage is a deliberate slice:

1. Update the vintage label + sha256 in this file.
2. Re-download via `urbanist-atlas-server etl download --country=...`.
3. Re-generate via `urbanist-atlas-server etl regenerate --country=...`.
4. Inspect the diff under `api/seed/` — large unexplained churn means
   the upstream changed semantics, not just vintage.
5. Commit `etl/SOURCES.md` + `api/seed/*` in one atomic commit.

Census ZCTA boundaries change every decennial census (next is 2030).
StatsCan PCCF updates quarterly; vintage upgrades on a slower cadence
are fine for our use case.

## Known data-vintage gaps

### Connecticut: ZCTA legacy counties vs. CBSA planning regions

**Symptom.** ~267 Connecticut residential ZIPs anchor at the bare `ct`
state node instead of their metro (Bridgeport-Stamford, Hartford, New
Haven, …), so a lookup for e.g. Stamford 06902 surfaces only
state-level orgs. The HUD-sourced P.O.-box/business ZIPs in the same
towns *do* reach their metro — that residential-vs-PObox split is the
tell.

**Cause — a county-vintage mismatch between two Census sources.** On
2022-06-06 the Census Bureau replaced Connecticut's 8 legacy counties
(FIPS `09001`–`09015`) with 9 planning regions as county-equivalents
(FIPS `09110`–`09190`). The two sources we join on county GEOID are now
different vintages:

- `list1_2023.csv` (CBSA delineation, **July 2023**) keys CT metros by
  the **new planning-region** GEOIDs → these become the keys of
  `countyToMSA`.
- `tab20_zcta520_county20_natl.txt` (ZCTA→county, **2020**) keys CT
  ZCTAs by the **legacy county** GEOIDs.

So `countyToMSA[<legacy CT county>]` misses, the county→MSA tier fails,
and every CT ZCTA ZIP falls through to the state. (HUD's crosswalk
already uses current FIPS, which is why HUD-anchored CT ZIPs resolve
correctly.)

**Why "just bump the source" doesn't work.** The ZCTA→county
relationship file is a frozen 2020-decennial product; per the Census
notice it keeps the 8 legacy counties indefinitely (datasets published
before 2022-06-01 are exempt from the switch), and the ZCTA series isn't
re-released until the 2030 boundaries. There is **no drop-in national
ZCTA→county-equivalent file** that uses planning regions — the
transition lives in CT-specific 2024 relationship files and tract/town
crosswalks that don't map ZIP/ZCTA directly, and planning regions don't
nest in legacy counties (so a flat legacy-county→region alias is lossy).
See the Federal Register notice and the Census relationship-files /
2024-CT record-layout pages:
- https://www.federalregister.gov/documents/2022/06/06/2022-12063/change-to-county-equivalents-in-the-state-of-connecticut
- https://www.census.gov/geographies/reference-files/time-series/geo/relationship-files.html
- https://www.census.gov/programs-surveys/geography/technical-documentation/records-layout/2024-connecticut-record-layout.html

**Fix (implemented): HUD fallback for retired CT FIPS.** The repo
already vendors a current-vintage, ZIP-level, authoritative source — the
HUD ZIP→County crosswalk — that maps every CT ZIP to the correct
planning region. `ReconcileCTLegacyCounties`
(`internal/etl/us/crosswalk.go`) runs between the ZCTA pass and the HUD
backfill: for each ZCTA anchor that fell through to the bare state
*because its source county is a retired CT legacy code* (`09001`–`09015`,
the `ctLegacyCounties` set), it re-resolves the ZIP through HUD's current
planning-region county and the standard county fallback chain. A more
specific result (metro, county-leaf) replaces the anchor, tagged
`ct-reconciled:<tier>`; anchors that already won a finer tier (the
bridgeport city-leaf) and rural ZIPs HUD can't improve are left at their
existing anchor. On a full `etl regenerate` this repairs **all ~267
stranded CT ZIPs** (Hartford/New Haven/New London included), needs no new
download, and self-heals future county-vintage skew. It is a deliberate,
documented exception to the otherwise-strict "HUD is additive-only, never
overrides a ZCTA row" rule — scoped narrowly to retired CT legacy
counties so it can't silently reshape anchors elsewhere. The earlier
per-ZIP `zipAnchorOverride` patch has been removed.

> **Seed note — committed seed is now regenerated.** The fix lives in the
> ETL *code*; `api/seed/postal_codes_us.csv` is a generated artifact, and
> the runtime serves whatever that committed CSV says. The committed
> snapshot **has now been regenerated** against the canonical HUD
> vintage pinned in the table above (sha256 verified before regenerate),
> so `postal_codes_us.csv` and `regions_us_msas.toml` match
> `etl regenerate --country=US` byte-for-byte. The full CT reconcile now
> ships in the seed: Hartford/New Haven/New London/Norwich residential
> ZIPs resolve to their metro, not just lower Fairfield.
>
> Concretely, the regenerate reconciled **221** CT ZIPs from bare `ct` to
> their metro; **200** of those were newly written (the ~21 lower-Fairfield
> rows were already hand-pointed at `bridgeport-ct-metro` in the original
> Stamford slice, so they were no-ops). **61** stranded CT ZIPs have no
> HUD-resolvable MSA and correctly remain at bare `ct` — which is why the
> real diff is **200 rows, not the ~246 this note previously estimated**
> (267 stranded − 21 ≈ 246 over-counted the 61 unresolvable ones).
>
> The "same vintage → byte-identical output" determinism invariant
> (CLAUDE.md / above) therefore holds again for the pinned HUD
> vintage, and as of #67 it is **checked, not honor-system**. The
> `seed-check` CI gate (`just seed-check`) regenerates the HUD-free
> region files (`regions_us_msas.toml`, `regions_ca_cmas.toml`) from the
> pinned public sources and fails the build on drift — mirroring
> `api-gen-check` / `web-gen-check`. The HUD-dependent US postal CSV and
> the 155 MB-FSA-dependent CA postal CSV can't run in CI (HUD is
> account-gated; the FSA is too large to fetch each run), so their
> generator logic is instead locked by golden-determinism tests
> (`TestRegenerate_GoldenDeterminism` in `internal/etl/{us,ca}`), which
> push tiny synthetic sources — including a synthetic HUD — through the
> full pipeline and assert byte-for-byte output under `just api-test`.
>
> The `bridgeport-ct-metro → [nyc-tristate, ct]` parent edge needed for
> the Tri-State result is independent of the seed regeneration and is
> already committed in `regions_us_msa_overrides.toml` and
> `regions_us_msas.toml`.

**Generalizing beyond CT (when, not now).** The reconcile is scoped to
`ctLegacyCounties` because CT (June 2022) is the *only* county recode in
the gap between our two sources' vintages (ZCTA 2020 ↔ CBSA 2023), so
that set is the entire problem today. But the ZCTA→county file stays
frozen at 2020 counties until the 2030 census while CBSA delineations
keep advancing, so **every future county recode silently joins this
failure class** — CT is just the first. The principled generalization
triggers on the symptom instead of a hardcoded set: a ZCTA stranded at
state whose source county GEOID is absent from the *current national
county universe* is stale → reconcile via HUD. That requires vendoring
one small extra source — a current national county gazetteer — to tell a
stale county apart from a legitimately non-metro rural county
(`countyToMSA` can't serve as that universe; rural counties are validly
absent from it). Deliberately **not** a blanket
"ZCTA-at-state → prefer HUD": that would re-litigate the intentional
ZCTA-over-HUD primacy (see the postal-coverage design) and pull
genuinely-rural ZIPs into adjacent metros. Generalize for real only when
a second state actually trips this.
