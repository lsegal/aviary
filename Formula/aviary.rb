# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.201'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.201/aviary_v1.0.201_darwin_arm64.tar.gz'
      sha256 '4893eb94e26d83eca04da17ed3fa19925c1a18e41c1b3c1274859b7d71b23e44'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.201/aviary_v1.0.201_darwin_amd64.tar.gz'
      sha256 'f3d3ee205719dd44bae130265aa97a9dbfeeb9299fe4a29db076d6dde4895293'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.201/aviary_v1.0.201_linux_arm64.tar.gz'
      sha256 'f0edfcebb4ca69e42093a43b817e99a658df32ca9c0032aaf3caf6b5c8ad7dcd'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.201/aviary_v1.0.201_linux_amd64.tar.gz'
      sha256 'e02724694c968b49983f89a44de2c6fe4b3fec3bf980ddc088526feeb3096414'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
