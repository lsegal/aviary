# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.218'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.218/aviary_v1.0.218_darwin_arm64.tar.gz'
      sha256 '9fd63d0fd4cf68c96aaef6ada4b60dd4e0f8fa30a61ab74b110925bafae72d64'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.218/aviary_v1.0.218_darwin_amd64.tar.gz'
      sha256 'ebda397028817aa03ed09c29eb76745005f90163b011d28bd1e173ab0f3509a1'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.218/aviary_v1.0.218_linux_arm64.tar.gz'
      sha256 '4083fd298c716e79d649784d5866526694b0a4b1cfd338a62743c7a9843b5575'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.218/aviary_v1.0.218_linux_amd64.tar.gz'
      sha256 '2ad19d0463baa6cd04771c3dbe94f83123ca560c9c900689ab1b8828faf2b217'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
