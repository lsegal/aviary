# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.340'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.340/aviary_v1.0.340_darwin_arm64.tar.gz'
      sha256 '5a868e16f38144896e8e4aa325178c04eea1aab388faeb4e59be395a9262ebb6'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.340/aviary_v1.0.340_darwin_amd64.tar.gz'
      sha256 'db35a0b36030dc9c05f7d892e088fe58b9c8889dde56957ead8b6174ae8c53a9'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.340/aviary_v1.0.340_linux_arm64.tar.gz'
      sha256 '2ee59bfffe67f03e46d4a06bb3425b1c7e2d299dab788087129f1f6c01933f4e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.340/aviary_v1.0.340_linux_amd64.tar.gz'
      sha256 '8ca5c4d8225a8d3102fe1d5514eda77b162bdf6e0f57edfd46e8a459d4f0d108'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
