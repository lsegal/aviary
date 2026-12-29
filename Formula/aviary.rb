# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.347'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.347/aviary_v1.0.347_darwin_arm64.tar.gz'
      sha256 'e831651b8524aaefc47fa2ef9118a96adb0bfde9d7fb6407c0b7936f17a705dd'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.347/aviary_v1.0.347_darwin_amd64.tar.gz'
      sha256 'f143bdc8bd27a395ef9e04c5339e5fb6a0c1275d4717026cb73d5ef4a9a55062'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.347/aviary_v1.0.347_linux_arm64.tar.gz'
      sha256 'c487166fad1e58a1d354de8a5ba50661f0b3273ccad4e350eb40f0bf70de8019'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.347/aviary_v1.0.347_linux_amd64.tar.gz'
      sha256 '0417764de51f1a333a7a43b1a1a5223d692e369ad690ddad88031c61e0da2e46'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
