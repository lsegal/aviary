# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.355'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.355/aviary_v1.0.355_darwin_arm64.tar.gz'
      sha256 'fca8847e6a39db2fead144156fe4492b57ddf2586681f89c53eb22dfdeed0e57'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.355/aviary_v1.0.355_darwin_amd64.tar.gz'
      sha256 'eac4246a6d8c34c15e22621ada3db291f6a89958b9b82663fc53d3e3d7295ba0'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.355/aviary_v1.0.355_linux_arm64.tar.gz'
      sha256 '478fc5d77522dfca910dd242052d17c96af01253e803cbd979568c1b7675f0e1'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.355/aviary_v1.0.355_linux_amd64.tar.gz'
      sha256 '04bdf7212624b30f24808fe769e2bb488396958f56a46a3ab5428dd4387533a8'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
