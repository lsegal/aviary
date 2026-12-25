# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.304'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.304/aviary_v1.0.304_darwin_arm64.tar.gz'
      sha256 '9ecef669de90dd82d8eba64852eb697d08c34c603e41f763a362c39471b8371e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.304/aviary_v1.0.304_darwin_amd64.tar.gz'
      sha256 '070e5fad9f1f68ed68b56136a52173425e3fd8b0c4c55872686bef57068581f0'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.304/aviary_v1.0.304_linux_arm64.tar.gz'
      sha256 '622e7f7a8c43bf574c5ae5009ac7c5a334eb91c5e85b7b4c4d30ff6d03756f88'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.304/aviary_v1.0.304_linux_amd64.tar.gz'
      sha256 'da8458a6c49fe4e8ed88e3d731a605afd870a0f272753f119754953a6a3acbc6'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
