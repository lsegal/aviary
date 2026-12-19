# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.237'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.237/aviary_v1.0.237_darwin_arm64.tar.gz'
      sha256 '54b5be70193dd6e2cc9a6c19c283ba9ea9e6826f458788a8222ba4b92a323c1f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.237/aviary_v1.0.237_darwin_amd64.tar.gz'
      sha256 'e1c6e92dd38e6ab6a2318fda1a1a66fc7f4dc3b047ceda66beef5b2602c1601c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.237/aviary_v1.0.237_linux_arm64.tar.gz'
      sha256 '1f3392ab6c0ec7086dc6e8b40c47854b8a0ea5b100972e799e8f2b479e5ecef4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.237/aviary_v1.0.237_linux_amd64.tar.gz'
      sha256 '90f73c14abae3a15f6c0f692276c594068b19242afedb03685ccccbf1131f08d'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
