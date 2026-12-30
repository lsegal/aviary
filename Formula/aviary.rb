# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.360'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.360/aviary_v1.0.360_darwin_arm64.tar.gz'
      sha256 '3d1603574e8f8bf039a8b54b43874295b1ec36227d96c890cbfaa050ad793ad8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.360/aviary_v1.0.360_darwin_amd64.tar.gz'
      sha256 '12d334c8620e76209ef78720dd9e88c69616446351e122ee2de34e1ccd71b7a4'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.360/aviary_v1.0.360_linux_arm64.tar.gz'
      sha256 'c518add223e40db44761e115c99e780de8a52245d2171aa78eed87acca272926'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.360/aviary_v1.0.360_linux_amd64.tar.gz'
      sha256 'e7319ada6cbe31e633cae39aafb67d5d7bdcbc7295082f4f8a4b68c0c9cd41c2'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
