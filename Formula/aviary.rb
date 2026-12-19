# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.235'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.235/aviary_v1.0.235_darwin_arm64.tar.gz'
      sha256 '3f336166c1c99bcafd28743b2e95276918ba8ccf0c52031f6f7b76a6da26fb11'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.235/aviary_v1.0.235_darwin_amd64.tar.gz'
      sha256 '3e46c1781e71cf7b0bd5618f13828977bf089301bca1ee238fa29839f0e5b286'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.235/aviary_v1.0.235_linux_arm64.tar.gz'
      sha256 'fba7e9583672749476d7699e2512c514b3861dd591edbc9100cbcfbaefa0e0e7'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.235/aviary_v1.0.235_linux_amd64.tar.gz'
      sha256 '3f7731a4271b9e6eee97392ca46aed70b1e4b40795632912fbcf7b85ffad4a4c'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
