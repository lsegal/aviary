# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.309'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.309/aviary_v1.0.309_darwin_arm64.tar.gz'
      sha256 'f0069e88ba04f021565343607e7a8a7645a3b49ccde9884f170d46544fe1f5ce'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.309/aviary_v1.0.309_darwin_amd64.tar.gz'
      sha256 '86b2ed57209ea79b3ec13797a2d2ee12bd0ce1a87b39e03f8573b6eaacab896f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.309/aviary_v1.0.309_linux_arm64.tar.gz'
      sha256 '89738df0269f88c200a0a97c237dc9ab57bf577009b219acaa6e1be0ae4bc4ce'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.309/aviary_v1.0.309_linux_amd64.tar.gz'
      sha256 '57201c1c336e736d4717634b8f7ed3d932a1df092f947f49de1f38e5a72a1837'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
