# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.277'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.277/aviary_v1.0.277_darwin_arm64.tar.gz'
      sha256 '90079fa2d253710882b2354939b62e93ada92847a396cae8fd585e0464754095'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.277/aviary_v1.0.277_darwin_amd64.tar.gz'
      sha256 '4f2aab47aecdd46354097531606a8fa2d623c3af17ec46e5b69a68d6c3c04e0c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.277/aviary_v1.0.277_linux_arm64.tar.gz'
      sha256 'eda54650f96115a4f09380d0e252328dad58d531ae4bae8e50415eac96a5aaf6'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.277/aviary_v1.0.277_linux_amd64.tar.gz'
      sha256 '7916b71666c68a783f5b8bd01d10fe825d09766e4575d5396c6f370c6c32fb54'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
