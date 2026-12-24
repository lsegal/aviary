# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.290'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.290/aviary_v1.0.290_darwin_arm64.tar.gz'
      sha256 '4e2d954ffbef8a927b4ae3be7dd6ffd2d239908f9e0166c858927100b2e377c7'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.290/aviary_v1.0.290_darwin_amd64.tar.gz'
      sha256 'bb373087ebb63f0af0e47cb44767a3d4e589500cc1e0f5db4c3a1a2caf7e360f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.290/aviary_v1.0.290_linux_arm64.tar.gz'
      sha256 '019f4fe2706d85c0c064b5d9870ea8f3bbe5719e543e2d90ef48d55a333116cc'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.290/aviary_v1.0.290_linux_amd64.tar.gz'
      sha256 '1c94d66da66dc74bb8be59f903c0573aa211f5635e65c40cc01dae2ec5e5ce32'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
