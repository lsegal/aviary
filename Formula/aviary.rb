# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.52'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.52/aviary_v1.0.52_darwin_arm64.tar.gz'
      sha256 '32a75c4ee8716b3847c4477fc04f2c21067afa80bf02ef7f25f831c795e1f9f3'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.52/aviary_v1.0.52_darwin_amd64.tar.gz'
      sha256 '2ea30eae8365273737cc48475402e5b56507a3ace0878a225bc826c88440c3cb'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.52/aviary_v1.0.52_linux_arm64.tar.gz'
      sha256 'bc96252054383ca9b464f051dc0f32665b66463f8ba630f31d563cb5a4e7c45c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.52/aviary_v1.0.52_linux_amd64.tar.gz'
      sha256 '16835897f0e012ce86e71462f890b0e5c4c8ce9890db1e6ab258d59544c11e2f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
